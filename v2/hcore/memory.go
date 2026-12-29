package hcore

var (
	deviceMemoryLimit int64
	deviceLowMemory   bool
)

func SetDeviceMemory(limit int64, lowMemory bool) {
	deviceMemoryLimit = limit
	deviceLowMemory = lowMemory
}
