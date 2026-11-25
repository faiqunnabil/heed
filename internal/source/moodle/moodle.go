package moodle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"heed/internal/ports"
)

const (
	mobileService  = "moodle_mobile_app"
	maxBody        = 2 << 20
	defaultTimeout = 30 * time.Second
	actionPageSize = 50
	actionPages    = 10
	lookbackWindow = 60 * 24 * time.Hour
)

type TokenProvider func(ctx context.Context) (string, error)

type Client struct {
	base      string
	host      string
	token     TokenProvider
	client    *http.Client
	userAgent string
	now       func() time.Time
}

type Option func(*Client)

func WithHTTPClient(c *http.Client) Option { return func(m *Client) { m.client = c } }

func WithUserAgent(ua string) Option { return func(m *Client) { m.userAgent = ua } }

func WithClock(now func() time.Time) Option { return func(m *Client) { m.now = now } }

func New(baseURL string, token TokenProvider, opts ...Option) *Client {
	base := strings.TrimRight(baseURL, "/")
	c := &Client{base: base, token: token, userAgent: "heed", now: time.Now}
	if u, err := url.Parse(base); err == nil {
		c.host = strings.ToLower(u.Hostname())
	}
	for _, o := range opts {
		o(c)
	}
	if c.client == nil {
		c.client = &http.Client{Timeout: defaultTimeout}
	}
	return c
}

func sourceErr(kind error, msg string, err error) error {
	return &ports.SourceError{Kind: kind, Msg: msg, Err: err}
}

func (c *Client) Login(ctx context.Context, username, password string) (string, error) {
	form := url.Values{"username": {username}, "password": {password}, "service": {mobileService}}
	var resp struct {
		Token     string `json:"token"`
		Error     string `json:"error"`
		ErrorCode string `json:"errorcode"`
	}
	if err := c.post(ctx, "/login/token.php", form, &resp); err != nil {
		return "", err
	}
	switch {
	case resp.Token != "":
		return resp.Token, nil
	case resp.ErrorCode == "invalidlogin":
		return "", sourceErr(ports.ErrSourceAuth, "brone: the username or password was not accepted", nil)
	}
	return "", sourceErr(ports.ErrSourceAuth, "brone: login refused ("+resp.ErrorCode+")", nil)
}

func (c *Client) Verify(ctx context.Context, token string) (string, error) {
	var info struct {
		FullName string `json:"fullname"`
	}
	if err := c.call(ctx, token, "core_webservice_get_site_info", nil, &info); err != nil {
		return "", err
	}
	return info.FullName, nil
}

func (c *Client) Submitted(ctx context.Context, externalIDs []string) (map[string]bool, error) {
	token, err := c.token(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[int64]string{}
	for _, ext := range externalIDs {
		if id, ok := c.eventID(ext); ok {
			ids[id] = ext
		}
	}
	if len(ids) == 0 {
		return map[string]bool{}, nil
	}

	pending, err := c.pendingEvents(ctx, token)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for id, ext := range ids {
		if pending[id] {
			continue
		}
		done, err := c.eventCompleted(ctx, token, id)
		if err != nil {
			return out, err
		}
		if done {
			out[ext] = true
		}
	}
	return out, nil
}

func (c *Client) eventID(externalID string) (int64, bool) {
	num, host, ok := strings.Cut(strings.ToLower(externalID), "@")
	if !ok || host != c.host {
		return 0, false
	}
	id, err := strconv.ParseInt(num, 10, 64)
	return id, err == nil && id > 0
}

func (c *Client) pendingEvents(ctx context.Context, token string) (map[int64]bool, error) {
	pending := map[int64]bool{}
	after := int64(0)
	for range actionPages {
		params := url.Values{
			"timesortfrom": {strconv.FormatInt(c.now().Add(-lookbackWindow).Unix(), 10)},
			"limitnum":     {strconv.Itoa(actionPageSize)},
		}
		if after > 0 {
			params.Set("aftereventid", strconv.FormatInt(after, 10))
		}
		var resp struct {
			Events []struct {
				ID int64 `json:"id"`
			} `json:"events"`
		}
		if err := c.call(ctx, token, "core_calendar_get_action_events_by_timesort", params, &resp); err != nil {
			return nil, err
		}
		for _, e := range resp.Events {
			pending[e.ID] = true
		}
		if len(resp.Events) < actionPageSize {
			break
		}
		after = resp.Events[len(resp.Events)-1].ID
	}
	return pending, nil
}

func (c *Client) eventCompleted(ctx context.Context, token string, eventID int64) (bool, error) {
	var ev struct {
		Event struct {
			ModuleName string `json:"modulename"`
			Instance   int64  `json:"instance"`
		} `json:"event"`
	}
	params := url.Values{"eventid": {strconv.FormatInt(eventID, 10)}}
	if err := c.call(ctx, token, "core_calendar_get_calendar_event_by_id", params, &ev); err != nil {
		var me *moodleError
		if errors.As(err, &me) && !me.authFailure() {
			return false, nil
		}
		return false, err
	}
	instance := strconv.FormatInt(ev.Event.Instance, 10)

	switch ev.Event.ModuleName {
	case "assign":
		var st struct {
			LastAttempt struct {
				Submission     *struct{ Status string } `json:"submission"`
				TeamSubmission *struct{ Status string } `json:"teamsubmission"`
			} `json:"lastattempt"`
		}
		if err := c.call(ctx, token, "mod_assign_get_submission_status", url.Values{"assignid": {instance}}, &st); err != nil {
			return false, ignoreActivityError(err)
		}
		for _, s := range []*struct{ Status string }{st.LastAttempt.Submission, st.LastAttempt.TeamSubmission} {
			if s != nil && s.Status == "submitted" {
				return true, nil
			}
		}
	case "quiz":
		var at struct {
			Attempts []json.RawMessage `json:"attempts"`
		}
		params := url.Values{"quizid": {instance}, "status": {"finished"}}
		if err := c.call(ctx, token, "mod_quiz_get_user_attempts", params, &at); err != nil {
			return false, ignoreActivityError(err)
		}
		return len(at.Attempts) > 0, nil
	}
	return false, nil
}

func ignoreActivityError(err error) error {
	var me *moodleError
	if errors.As(err, &me) && !me.authFailure() {
		return nil
	}
	return err
}

type moodleError struct {
	Code    string `json:"errorcode"`
	Message string `json:"message"`
}

func (e *moodleError) Error() string { return "moodle: " + e.Code }

func (e *moodleError) authFailure() bool {
	switch e.Code {
	case "invalidtoken", "accessexception", "servicenotavailable", "usernotfullysetup":
		return true
	}
	return false
}

func (c *Client) call(ctx context.Context, token, function string, params url.Values, out any) error {
	form := url.Values{"wstoken": {token}, "wsfunction": {function}, "moodlewsrestformat": {"json"}}
	for k, v := range params {
		form[k] = v
	}
	var raw json.RawMessage
	if err := c.post(ctx, "/webservice/rest/server.php", form, &raw); err != nil {
		return err
	}
	var me moodleError
	if json.Unmarshal(raw, &me) == nil && me.Code != "" {
		if me.authFailure() {
			return sourceErr(ports.ErrSourceAuth, "brone: the mobile key was rejected", &me)
		}
		return &me
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("moodle: decode %s: %w", function, err)
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("moodle: cannot build request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.client.Do(req)
	if err != nil {
		return sourceErr(ports.ErrSourceUnavailable, "brone: request failed", withoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sourceErr(ports.ErrSourceUnavailable, fmt.Sprintf("brone: HTTP status %d", resp.StatusCode), nil)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return sourceErr(ports.ErrSourceUnavailable, "brone: reading response", withoutURL(err))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return sourceErr(ports.ErrSourceUnavailable, "brone: unexpected response", nil)
	}
	return nil
}

func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func (c *Client) LaunchURL() string {
	return "view-source:" + c.base + "/admin/tool/mobile/launch.php?service=" + mobileService + "&passport=heed&urlscheme=moodlemobile&confirmed=1"
}

var launchTokenRe = regexp.MustCompile(`token=([A-Za-z0-9+/_-]+=*)`)

func (c *Client) NormalizeKey(input string) string {
	s := strings.TrimSpace(input)
	m := launchTokenRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		raw, err := enc.DecodeString(m[1])
		if err != nil {
			continue
		}
		if parts := strings.Split(string(raw), ":::"); len(parts) >= 2 && parts[1] != "" {
			return parts[1]
		}
	}
	return s
}
