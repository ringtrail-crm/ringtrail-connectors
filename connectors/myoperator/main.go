package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// MyOperator's program (connector.yml beside it): its recordings and its Test connection, through
// its Call APIs (API reference: documenter.getpostman.com/view/38426694/2sAXqy3evq, Call Apis). The
// connection's API token goes in ?token= by the manifest's outbound.auth, to that host only: the
// connect service puts it in, so this program never sees it.
//   - call.end names its recording by file name only. Get Recording Link
//     (GET /recordings/link?token=…&file=…) answers {"status": "success", "url": …}, a temporary
//     address on a host the docs don't name ("https://<recording-host>/<company-id>/<file>.mp3").
//   - Test connection: Log Filters List (GET /filters?token=…), the plainest request that needs the token.
//   - Both answer HTTP 200 when they refuse: {"status": "error", "code": 404, "message": "not
//     authorized request, please verify the token"} (or code 400, "This not an authorized
//     request"); a recording not there (yet) is {"status": "error", "code": 404, "message": "no
//     voice file found"}, which the reference labels HTTP 400 in one place and 200 in another. So
//     the body decides, whatever the HTTP status, and only a refused token isn't tried again.
type myOperator struct{}

func main() { connect.Serve(myOperator{}) }

// api: MyOperator's Call APIs (a test build points it at a stand-in: -ldflags -X main.api=…).
var api = "https://developers.myoperator.co"

// A recording's file name as call.end gives it ("4awerwf234353tgr123.mp3"): never a path.
var fileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)

type answer struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	URL     string `json:"url"`
}

func (myOperator) get(c *connect.Ctx, path string, q url.Values) (*answer, error) {
	status, body, err := c.Get(api+path+"?"+q.Encode(), 64<<10)
	if err != nil {
		return nil, err
	}
	var a answer
	isJSON := json.Unmarshal(body, &a) == nil
	switch {
	case isJSON && a.Status != "success" && strings.Contains(strings.ToLower(a.Message), "authorized"):
		return nil, connect.NoRetry("MyOperator refused the API token")
	case status != 200 && isJSON && a.Message != "":
		return nil, fmt.Errorf("MyOperator answered HTTP %d: %s", status, cut(a.Message, 80))
	case status != 200:
		return nil, fmt.Errorf("MyOperator answered HTTP %d", status)
	case !isJSON:
		return nil, errors.New("MyOperator's answer isn't JSON")
	}
	return &a, nil
}

func (m myOperator) RecordingLink(c *connect.Ctx, file string) (string, error) {
	if !fileName.MatchString(file) {
		return "", connect.NoRetry("%q isn't a recording's file name", cut(file, 40))
	}
	a, err := m.get(c, "/recordings/link", url.Values{"file": {file}})
	if errors.Is(err, connect.ErrNoCredentials) {
		return "", connect.Errorf(connect.ErrNoCredentials, "%s", "add the MyOperator API token to bring recordings in")
	}
	if err != nil {
		return "", err
	}
	if a.Status != "success" || a.URL == "" {
		return "", fmt.Errorf("MyOperator: %s", cut(a.Message, 80)) // "no voice file found": maybe not yet
	}
	return a.URL, nil
}

func (m myOperator) Check(c *connect.Ctx) (bool, string) {
	a, err := m.get(c, "/filters", url.Values{})
	switch {
	case errors.Is(err, connect.ErrNoCredentials):
		return true, "Calls come in without their recordings: add the MyOperator API token (Developer API › Calling API › Manage) to bring them in."
	case errors.Is(err, connect.ErrNoRetry):
		return false, "MyOperator refused the API token: copy it again from Developer API › Calling API › Manage."
	case err != nil:
		return false, "couldn't reach MyOperator: " + err.Error()
	case a.Status != "success":
		return false, "MyOperator: " + cut(a.Message, 80)
	}
	return true, "The API token works: recordings come in with each call."
}

// cut: s at most n characters.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
