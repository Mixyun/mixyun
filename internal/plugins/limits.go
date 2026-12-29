package plugins

import (
	"errors"
	"reflect"

	"github.com/grafana/sobek"
)

// Limits are per runtime. Leave room for parallel searches, radio and lyrics
// while bounding both sides of the asynchronous bridge independently.
const (
	maxNetwork      = 16
	maxAsync        = 64
	maxTimers       = 128
	maxSourceCalls  = 32
	maxResultBytes  = 16 << 20
	maxResultValues = 256 << 10
)

var (
	errNetworkLimit = errors.New("plugin network request limit reached")
	errAsyncLimit   = errors.New("plugin asynchronous task limit reached")
	errTimerLimit   = errors.New("plugin timer limit reached")
	errSourceLimit  = errors.New("plugin source call limit reached")
	errResultLimit  = errors.New("plugin response too large")
)

func limitCode(err error) string {
	switch err {
	case errNetworkLimit, errAsyncLimit, errTimerLimit, errSourceLimit:
		return "RESOURCE_LIMIT"
	case errResultLimit:
		return "RESPONSE_TOO_LARGE"
	}
	return ""
}

func (pl *plugin) jsFailure(err error) *sobek.Object {
	failure := pl.vm.NewGoError(err)
	code := limitCode(err)
	if code == "" {
		code = transportCode(err)
	}
	if code != "" {
		_ = failure.Set("code", code)
	}
	return failure
}

// Export would recursively copy even ordinary JS objects before JSON encoding.
func isPromise(v sobek.Value) bool {
	return v != nil && v.ExportType() == reflect.TypeOf((*sobek.Promise)(nil))
}

// The replacer sees the values after toJSON. Bound traversal and cumulative
// string length during encoding (including repeated references and sparse
// arrays), then check the exact UTF-8 size before decoding on the host.
func (pl *plugin) resultJSON(v sobek.Value) (string, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return "null", nil
	}
	remaining, values := maxResultBytes, maxResultValues
	guard := pl.vm.ToValue(func(c sobek.FunctionCall) sobek.Value {
		values--
		if key, ok := c.Argument(0).(sobek.String); ok {
			remaining -= key.Length()
		}
		value := c.Argument(1)
		if text, ok := value.(sobek.String); ok {
			remaining -= text.Length()
		}
		if remaining < 0 || values < 0 {
			panic(pl.jsFailure(errResultLimit))
		}
		return value
	})
	out, err := pl.stringify(sobek.Undefined(), v, guard)
	if remaining < 0 || values < 0 {
		return "", errResultLimit
	}
	if err != nil {
		return "", err
	}
	if out == nil || sobek.IsUndefined(out) {
		return "null", nil
	}
	if s, ok := out.(sobek.String); ok && s.Length() > maxResultBytes {
		return "", errResultLimit
	}
	text := out.String()
	if len(text) > maxResultBytes {
		return "", errResultLimit
	}
	return text, nil
}
