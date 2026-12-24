package control

import (
	"context"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

// Account exposes only display fields to the local controller. Plugin errors
// can contain private request data and must not cross the connection.
type Account struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SignedIn    bool   `json:"signed_in"`
	Detail      string `json:"detail,omitempty"`
	Unavailable bool   `json:"unavailable,omitempty"`
	NoAuth      bool   `json:"no_auth,omitempty"`
}

func PluginAccounts(ctx context.Context, reg *pluginsources.Registry) []Account {
	if reg == nil {
		return nil
	}
	// Leave time for the controller to receive the other rows if multiple
	// providers time out during the same refresh.
	ctx, done := context.WithTimeout(ctx, 8*time.Second)
	defer done()
	var rows []Account
	for _, e := range reg.List() {
		row := Account{ID: string(e.Source), Name: e.Name, NoAuth: !e.Auth}
		if e.Auth && ctx.Err() != nil {
			row.Unavailable = true
		} else if e.Auth {
			request, cancel := context.WithTimeout(ctx, 3*time.Second)
			st, err := reg.Account(request, e.Source)
			cancel()
			row.Unavailable = err != nil
			row.SignedIn = st.SignedIn
			row.Detail = strings.Join(strings.Fields(st.Name+" "+st.Benefit), " ")
		}
		rows = append(rows, row)
	}
	return rows
}
