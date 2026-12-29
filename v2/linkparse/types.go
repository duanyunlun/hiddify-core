package linkparse

import (
	"errors"
	"fmt"

	"github.com/sagernet/sing-box/option"
)

var (
	ErrEmpty     = errors.New("the content is empty")
	ErrHTML      = errors.New("the content is a web page (HTML), not a subscription")
	ErrNoProxies = errors.New("no supported proxy found")
)

type SkippedLink struct {
	Number int
	Name   string
	Reason string
}

type Result struct {
	Options *option.Options
	Skipped []SkippedLink
}

func (s SkippedLink) String() string {
	if s.Name != "" {
		return fmt.Sprintf("%s: %s", s.Name, s.Reason)
	}
	return s.Reason
}
