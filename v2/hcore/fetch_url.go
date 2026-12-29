package hcore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/http/httpguts"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	fetchURLTimeout = 30 * time.Second
	fetchURLBodyMax = 16 << 20
)

func (s *CoreService) FetchUrl(ctx context.Context, req *FetchUrlRequest) (*FetchUrlResponse, error) {
	timeout := fetchURLTimeout
	if req.TimeoutMs > 0 {
		timeout = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	request, err := newFetchURLRequest(ctx, req.Url, req.UserAgent, req.Headers)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	transports := fetchTransports(req.Proxy)
	var lastResp *FetchUrlResponse
	for _, tr := range transports {
		resp, err := fetchURLWith(ctx, request.Clone(ctx), tr.transport)
		if err != nil {
			return nil, err
		}
		resp.Via = tr.via
		lastResp = resp
		if resp.Error == FetchUrlError_FETCH_URL_ERROR_NONE {
			return resp, nil
		}
	}
	return lastResp, nil
}

type namedTransport struct {
	via       string
	transport http.RoundTripper
}

func fetchTransports(proxyAddr string) []namedTransport {
	var list []namedTransport
	proxyAddr = strings.TrimSpace(proxyAddr)
	if proxyAddr == "" && static.ListenPort > 0 && currentCoreState() == CoreStates_STARTED {
		proxyAddr = fmt.Sprintf("http://127.0.0.1:%d", static.ListenPort)
	}
	if proxyAddr != "" {
		if !strings.Contains(proxyAddr, "://") {
			proxyAddr = "http://" + proxyAddr
		}
		if u, err := url.Parse(proxyAddr); err == nil {
			list = append(list, namedTransport{
				via: "proxy",
				transport: &http.Transport{
					Proxy: http.ProxyURL(u),
					DialContext: (&net.Dialer{
						Timeout:   10 * time.Second,
						KeepAlive: 30 * time.Second,
					}).DialContext,
					TLSHandshakeTimeout: 10 * time.Second,
				},
			})
		}
	}
	list = append(list, namedTransport{
		via: "direct",
		transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	})
	return list
}

func newFetchURLRequest(ctx context.Context, target string, userAgent string, headers []*HttpHeader) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return nil, status.Errorf(codes.InvalidArgument, "unsupported scheme %q", request.URL.Scheme)
	}
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for _, header := range headers {
		if !httpguts.ValidHeaderFieldName(header.Name) || !httpguts.ValidHeaderFieldValue(header.Value) {
			return nil, status.Errorf(codes.InvalidArgument, "invalid header %q", header.Name)
		}
		request.Header.Set(header.Name, header.Value)
	}
	return request, nil
}

func fetchURLWith(ctx context.Context, request *http.Request, transport http.RoundTripper) (*FetchUrlResponse, error) {
	client := &http.Client{Transport: transport}
	response, err := client.Do(request)
	if err != nil {
		return fetchURLFailure(ctx, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, fetchURLBodyMax+1))
	if err != nil {
		return fetchURLFailure(ctx, err)
	}
	if len(body) > fetchURLBodyMax {
		return &FetchUrlResponse{
			Error:       FetchUrlError_FETCH_URL_ERROR_TOO_LARGE,
			ErrorDetail: fmt.Sprintf("body over %d bytes", fetchURLBodyMax),
		}, nil
	}

	result := &FetchUrlResponse{StatusCode: int32(response.StatusCode), Body: body}
	for name, values := range response.Header {
		for _, value := range values {
			result.Headers = append(result.Headers, &HttpHeader{Name: strings.ToLower(name), Value: value})
		}
	}
	return result, nil
}

func fetchURLFailure(ctx context.Context, err error) (*FetchUrlResponse, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, status.Error(codes.Canceled, "cancelled")
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	code := FetchUrlError_FETCH_URL_ERROR_OTHER
	var dnsErr *net.DNSError
	var netErr net.Error
	text := strings.ToLower(err.Error())
	switch {
	case errors.As(err, &dnsErr):
		code = FetchUrlError_FETCH_URL_ERROR_DNS
	case strings.Contains(text, "certificate") || strings.Contains(text, "x509"):
		code = FetchUrlError_FETCH_URL_ERROR_CERTIFICATE
	case strings.Contains(text, "network is unreachable") || strings.Contains(text, "no route to host"):
		code = FetchUrlError_FETCH_URL_ERROR_UNREACHABLE
	case strings.Contains(text, "refused"):
		code = FetchUrlError_FETCH_URL_ERROR_REFUSED
	case strings.Contains(text, "reset by peer") || strings.Contains(text, "forcibly closed"):
		code = FetchUrlError_FETCH_URL_ERROR_RESET
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		code = FetchUrlError_FETCH_URL_ERROR_TIMEOUT
	case strings.Contains(text, "tls"):
		code = FetchUrlError_FETCH_URL_ERROR_TLS
	}
	return &FetchUrlResponse{Error: code, ErrorDetail: redactString(err.Error())}, nil
}

var downloadIdleTimeout = 30 * time.Second

const (
	downloadProgressEvery = 200 * time.Millisecond
	downloadPartSuffix    = ".part"
)

var errDownloadStalled = errors.New("no data")

func (s *CoreService) DownloadFile(req *DownloadFileRequest, stream grpc.ServerStreamingServer[DownloadFileProgress]) error {
	if req.Path == "" {
		return status.Error(codes.InvalidArgument, "no path")
	}
	ctx := stream.Context()
	request, err := newFetchURLRequest(ctx, req.Url, req.UserAgent, nil)
	if err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(req.Path), 0o755); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	var lastSent time.Time
	progress := func(received, total int64) error {
		if time.Since(lastSent) < downloadProgressEvery {
			return nil
		}
		lastSent = time.Now()
		return stream.Send(&DownloadFileProgress{Received: received, Total: total})
	}
	transports := fetchTransports(req.Proxy)
	var lastResp *FetchUrlResponse
	var received, total int64
	for _, tr := range transports {
		resp, n, size, err := downloadToFile(ctx, request, tr.transport, req.Path, progress)
		received, total = n, size
		if err != nil {
			return err
		}
		resp.Via = tr.via
		lastResp = resp
		if resp.Error == FetchUrlError_FETCH_URL_ERROR_NONE {
			break
		}
	}
	return stream.Send(&DownloadFileProgress{
		Received:    received,
		Total:       total,
		Done:        true,
		Error:       lastResp.Error,
		ErrorDetail: lastResp.ErrorDetail,
		StatusCode:  lastResp.StatusCode,
		Via:         lastResp.Via,
	})
}

func downloadToFile(ctx context.Context, request *http.Request, transport http.RoundTripper, path string,
	progress func(received, total int64) error,
) (*FetchUrlResponse, int64, int64, error) {
	part := path + downloadPartSuffix
	var offset int64
	if info, err := os.Stat(part); err == nil && info.Mode().IsRegular() {
		offset = info.Size()
	}
	response, received, total, restart, err := downloadPart(ctx, request, transport, part, offset, progress)
	if restart {
		os.Remove(part)
		response, received, total, _, err = downloadPart(ctx, request, transport, part, 0, progress)
	}
	if err != nil || response.Error != FetchUrlError_FETCH_URL_ERROR_NONE ||
		response.StatusCode < 200 || response.StatusCode > 299 {
		return response, received, total, err
	}
	if err := os.Rename(part, path); err != nil {
		return nil, received, total, status.Error(codes.FailedPrecondition, err.Error())
	}
	return response, received, total, nil
}

func downloadPart(ctx context.Context, request *http.Request, transport http.RoundTripper, part string, offset int64,
	progress func(received, total int64) error,
) (_ *FetchUrlResponse, received int64, total int64, restart bool, _ error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	idle := time.AfterFunc(downloadIdleTimeout, func() { cancel(errDownloadStalled) })
	defer idle.Stop()
	failure := func(err error) (*FetchUrlResponse, int64, int64, bool, error) {
		if errors.Is(context.Cause(ctx), errDownloadStalled) {
			return &FetchUrlResponse{Error: FetchUrlError_FETCH_URL_ERROR_TIMEOUT, ErrorDetail: "no data for " + downloadIdleTimeout.String()}, received, -1, false, nil
		}
		response, err := fetchURLFailure(ctx, err)
		return response, received, -1, false, err
	}

	request = request.Clone(ctx)
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return failure(err)
	}
	defer response.Body.Close()
	result := &FetchUrlResponse{StatusCode: int32(response.StatusCode)}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	total = response.ContentLength
	switch {
	case offset > 0 && response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return result, 0, -1, true, nil
	case offset > 0 && response.StatusCode == http.StatusPartialContent:
		start, size, ok := parseContentRange(response.Header.Get("Content-Range"))
		if !ok || start != offset {
			return result, 0, -1, true, nil
		}
		flags = os.O_WRONLY | os.O_APPEND
		received = offset
		total = size
		if total < 0 && response.ContentLength >= 0 {
			total = offset + response.ContentLength
		}
		result.StatusCode = http.StatusOK
	case response.StatusCode < 200 || response.StatusCode > 299:
		return result, 0, response.ContentLength, false, nil
	}

	file, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return nil, received, -1, false, status.Error(codes.FailedPrecondition, err.Error())
	}
	defer file.Close()
	buffer := make([]byte, 64<<10)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			idle.Reset(downloadIdleTimeout)
			if _, err := file.Write(buffer[:n]); err != nil {
				return nil, received, total, false, status.Error(codes.FailedPrecondition, err.Error())
			}
			received += int64(n)
			if err := progress(received, total); err != nil {
				return nil, received, total, false, err
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			response, _, _, _, err := failure(readErr)
			return response, received, total, false, err
		}
	}
	if total >= 0 && received != total {
		return &FetchUrlResponse{Error: FetchUrlError_FETCH_URL_ERROR_OTHER, ErrorDetail: "connection closed before whole file received"}, received, total, false, nil
	}
	if err := file.Close(); err != nil {
		return nil, received, total, false, status.Error(codes.FailedPrecondition, err.Error())
	}
	return result, received, total, false, nil
}

func parseContentRange(value string) (start int64, size int64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(value), "bytes ")
	if !found {
		return 0, 0, false
	}
	span, sizeText, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, false
	}
	startText, _, found := strings.Cut(span, "-")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(startText), 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	if strings.TrimSpace(sizeText) == "*" {
		return start, -1, true
	}
	size, err = strconv.ParseInt(strings.TrimSpace(sizeText), 10, 64)
	if err != nil || size <= start {
		return 0, 0, false
	}
	return start, size, true
}
