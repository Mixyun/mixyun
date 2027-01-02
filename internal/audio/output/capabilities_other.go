//go:build !linux || android || (!amd64 && !arm64)

package output

// Capabilities reports the native rates available through this backend.
func Capabilities(id string) (OutputCapabilities, error) {
	rates, err := DeviceRates(id)
	return OutputCapabilities{Endpoint: id, NativeRates: rates}, err
}
