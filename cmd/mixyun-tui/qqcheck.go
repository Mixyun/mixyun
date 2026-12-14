package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/qqmusic/diagnostic"
)

var qqCheckSong = diagnostic.Check

type qqCheckResponse struct {
	diagnostic.CheckResult
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Source string `json:"source"`
}

// validateQQCheck accepts only the standalone diagnostic form. The MID must be
// a 14-character alphanumeric QQ Music song MID.
func validateQQCheck(r control.Request) error {
	if r.Source != qqSourceName {
		return errors.New("check requires --source qqmusic")
	}
	if r.Query != "" {
		return errors.New("check does not accept --query")
	}
	if r.Limit != 0 {
		return errors.New("check does not accept --limit")
	}
	if !qqmusic.ValidMID(r.ID) {
		return errors.New("check requires --id with a 14-character song MID")
	}
	return nil
}

// qqCheckCommand runs the diagnostic without resolving a data directory,
// contacting a running player or touching credentials. A return value of 0
// means the check itself succeeded, including restricted and unavailable
// results; 1 means the backend failed; 2 means the arguments were invalid.
func qqCheckCommand(ctx context.Context, r control.Request, parseErr error, asJSON bool, out, errOut io.Writer) int {
	res := qqCheckResponse{Source: qqSourceName}
	res.State = "unknown"
	if parseErr != nil {
		res.Error = parseErr.Error()
		return writeQQCheck(res, asJSON, out, errOut, 2)
	}
	result, err := qqCheckSong(ctx, r.ID)
	res.CheckResult = result
	if err != nil {
		res.MID = r.ID
		res.State = "unknown"
		res.Error = err.Error()
		return writeQQCheck(res, asJSON, out, errOut, 1)
	}
	res.OK = true
	return writeQQCheck(res, asJSON, out, errOut, 0)
}

func writeQQCheck(res qqCheckResponse, asJSON bool, out, errOut io.Writer, code int) int {
	if asJSON {
		if err := json.NewEncoder(out).Encode(res); err != nil {
			return 1
		}
		return code
	}
	if !res.OK {
		fmt.Fprintln(errOut, "mixyun:", res.Error)
		return code
	}
	fmt.Fprintf(out, "%s\t%s\tcode %d\t%dms audio / %dms metadata\n",
		res.MID, res.State, res.Code, res.AudioMS, res.DurationMS)
	return code
}
