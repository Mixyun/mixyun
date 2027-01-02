package output

// PCMFormat describes one combination, not a product of independent lists.
// Empty fields are unknown. Layout lists channels in stream order.
type PCMFormat struct {
	SampleRate, Channels           int
	Layout                         string
	ValidBits, ContainerBits       int
	Encoding, ByteOrder, Alignment string
}

// Support is unknown until the backend has evidence for a feature.
type Support uint8

const (
	Unknown Support = iota
	Supported
	Unsupported
)

// OutputCapabilities is a snapshot of a route's declarations. Opening the
// stream is what determines whether the requested access is available.
type OutputCapabilities struct {
	Endpoint                                              string
	VendorID, ProductID, UACVersion                       string
	Exclusive, IntegerPCM, HardwareVolume, NativeDSD, DoP Support
	NativeRates                                           []int
	Formats                                               []PCMFormat
}

// OutputFormat keeps the engine request, backend choice and hardware
// readback independent. Exclusive access alone cannot verify sample values.
type OutputFormat struct {
	MinBufferFrames, MaxBufferFrames int
	Requested, Negotiated, Hardware  PCMFormat
	Exclusive                        bool
	BitPerfectVerified               bool
}
