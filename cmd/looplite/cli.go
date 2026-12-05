package main

// The CLI exit of the platform (规格五): the same operation catalog the MCP
// exit publishes, driven from a terminal. The CLI is a thin client of the
// HTTP API — it stores no state but the credential of its caller.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// cliCredentials is what `looplite login` leaves on disk: where the platform
// is and how to authenticate against it.
type cliCredentials struct {
	Server string `json:"server"`
	Token  string `json:"token,omitempty"`  // a personal access token, for agents
	Cookie string `json:"cookie,omitempty"` // a session cookie value, for humans
}

// cliClient calls the platform HTTP API as one identity.
type cliClient struct {
	server string
	header string // Authorization or Cookie header value
	http   *http.Client
	stdout io.Writer
	stderr io.Writer
}

// runCLI dispatches one client subcommand and returns the exit code.
func runCLI(args []string) int {
	client, err := loadCLIClient()
	if err != nil {
		fmt.Fprintln(os.Stderr, "looplite: "+err.Error())
		return 2
	}
	switch args[0] {
	case "login":
		err = client.login(args[1:])
	case "tasks":
		err = client.tasks(args[1:])
	case "resources":
		err = client.resources(args[1:])
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "looplite: "+err.Error())
		return 1
	}
	return 0
}

// cliCommand reports whether the first argument names a client subcommand;
// anything else starts the server.
func cliCommand(arg string) bool {
	switch arg {
	case "login", "tasks", "resources":
		return true
	}
	return false
}

// loadCLIClient resolves the server and the credential: the environment wins,
// then the stored credentials of `looplite login`.
func loadCLIClient() (*cliClient, error) {
	stored, _ := readCLICredentials()
	server := firstNonEmpty(os.Getenv("LOOPLITE_API_URL"), stored.Server, "http://localhost:8080")
	client := &cliClient{server: strings.TrimRight(server, "/"), stdout: os.Stdout, stderr: os.Stderr, http: &http.Client{Timeout: 30 * time.Second}}
	if token := strings.TrimSpace(os.Getenv("LOOPLITE_API_TOKEN")); token != "" {
		client.header = "Bearer " + token
		return client, nil
	}
	switch {
	case stored.Token != "":
		client.header = "Bearer " + stored.Token
	case stored.Cookie != "":
		client.header = "looplite_session=" + stored.Cookie
	}
	return client, nil
}

// login stores the credential of the caller. A personal access token is the
// agent path; a login and password mint a browser session for the human path.
func (c *cliClient) login(args []string) error {
	flags := flag.NewFlagSet("login", flag.ContinueOnError)
	server := flags.String("server", "", "platform URL, e.g. http://localhost:8080")
	token := flags.String("token", "", "personal access token (llp_...)")
	user := flags.String("user", "", "login name")
	password := flags.String("password", "", "password; LOOPLITE_PASSWORD works too")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *server != "" {
		c.server = strings.TrimRight(*server, "/")
	}
	credentials := cliCredentials{Server: c.server}
	switch {
	case strings.TrimSpace(*token) != "":
		credentials.Token = strings.TrimSpace(*token)
		c.header = "Bearer " + credentials.Token
	default:
		pw := firstNonEmpty(*password, os.Getenv("LOOPLITE_PASSWORD"))
		if *user == "" || pw == "" {
			return fmt.Errorf("login needs --token, or --user with --password (or LOOPLITE_PASSWORD)")
		}
		session, err := c.sessionCookie(*user, pw)
		if err != nil {
			return err
		}
		credentials.Cookie = session
		c.header = "looplite_session=" + session
	}
	if err := writeCLICredentials(credentials); err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "logged in against %s\n", c.server)
	return nil
}

// sessionCookie signs in and returns the session cookie value.
func (c *cliClient) sessionCookie(user, password string) (string, error) {
	payload, _ := json.Marshal(map[string]any{"login": user, "password": password})
	request, err := http.NewRequest(http.MethodPost, c.server+"/api/auth/password", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login refused: %s", response.Status)
	}
	for _, cookie := range response.Cookies() {
		if cookie.Name == "looplite_session" {
			return cookie.Value, nil
		}
	}
	return "", fmt.Errorf("the platform answered no session cookie")
}

// tasks drives the work order commands of 规格五.
func (c *cliClient) tasks(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("tasks needs a subcommand: list, show, claim, update, submit, comment")
	}
	switch args[0] {
	case "list":
		flags := flag.NewFlagSet("tasks list", flag.ContinueOnError)
		status := flags.String("status", "", "filter by status")
		mine := flags.Bool("mine", false, "only orders assigned to me")
		mentions := flags.Bool("mentions", false, "only orders that mention me")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		query := map[string]string{}
		if *status != "" {
			query["status"] = *status
		}
		if *mine {
			query["assignedToMe"] = "1"
		}
		if *mentions {
			query["mentionsMe"] = "1"
		}
		return c.print(http.MethodGet, "/api/work-orders", nil, query)
	case "show":
		id, err := oneArg(args[1:], "tasks show <id>")
		if err != nil {
			return err
		}
		return c.print(http.MethodGet, "/api/work-orders/"+id, nil, nil)
	case "claim":
		flags := flag.NewFlagSet("tasks claim", flag.ContinueOnError)
		expect := flags.Int64("expect-version", 0, "the version the caller read; 0 reads it first")
		id, err := idAndFlags(args[1:], flags)
		if err != nil {
			return err
		}
		version, err := c.expectVersion(id, *expect)
		if err != nil {
			return err
		}
		return c.print(http.MethodPost, "/api/work-orders/"+id+"/claim",
			map[string]any{"expectedVersion": version}, nil)
	case "update":
		flags := flag.NewFlagSet("tasks update", flag.ContinueOnError)
		action := flags.String("action", "", "start, progress, block, unblock or release")
		body := flags.String("body", "", "progress note or block reason")
		expect := flags.Int64("expect-version", 0, "the version the caller read; 0 reads it first")
		id, err := idAndFlags(args[1:], flags)
		if err != nil {
			return err
		}
		if *action == "" {
			return fmt.Errorf("tasks update needs --action")
		}
		version, err := c.expectVersion(id, *expect)
		if err != nil {
			return err
		}
		return c.print(http.MethodPatch, "/api/work-orders/"+id,
			map[string]any{"expectedVersion": version, "action": *action, "body": *body}, nil)
	case "submit":
		flags := flag.NewFlagSet("tasks submit", flag.ContinueOnError)
		expect := flags.Int64("expect-version", 0, "the version the caller read; 0 reads it first")
		var acceptance repeatedFlag
		flags.Var(&acceptance, "acceptance", "self-evaluation as id=pass or id=fail:note; repeatable")
		id, err := idAndFlags(args[1:], flags)
		if err != nil {
			return err
		}
		results, err := parseAcceptanceFlags(acceptance)
		if err != nil {
			return err
		}
		version, err := c.expectVersion(id, *expect)
		if err != nil {
			return err
		}
		return c.print(http.MethodPost, "/api/work-orders/"+id+"/submit",
			map[string]any{"expectedVersion": version, "acceptanceResults": results}, nil)
	case "comment":
		flags := flag.NewFlagSet("tasks comment", flag.ContinueOnError)
		body := flags.String("body", "", "the comment text")
		var mentions repeatedFlag
		flags.Var(&mentions, "mention", "a login name the comment mentions; repeatable")
		id, err := idAndFlags(args[1:], flags)
		if err != nil {
			return err
		}
		if strings.TrimSpace(*body) == "" {
			return fmt.Errorf("tasks comment needs --body")
		}
		return c.print(http.MethodPost, "/api/work-orders/"+id+"/comments",
			map[string]any{"body": *body, "mentions": []string(mentions)}, nil)
	default:
		return fmt.Errorf("unknown tasks subcommand %q", args[0])
	}
}

// resources drives the resource repository commands of 规格五.
func (c *cliClient) resources(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("resources needs a subcommand: list, get")
	}
	switch args[0] {
	case "list":
		flags := flag.NewFlagSet("resources list", flag.ContinueOnError)
		resourceType := flags.String("type", "", "cli_config, skill or mcp_server")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		query := map[string]string{}
		if *resourceType != "" {
			query["type"] = *resourceType
		}
		return c.print(http.MethodGet, "/api/resources", nil, query)
	case "get":
		flags := flag.NewFlagSet("resources get", flag.ContinueOnError)
		version := flags.Int("version", 0, "pin a version; 0 reads the current one")
		if len(args) < 3 {
			return fmt.Errorf("usage: resources get <type> <id> [--version N]")
		}
		if err := flags.Parse(args[3:]); err != nil {
			return err
		}
		query := map[string]string{}
		if *version > 0 {
			query["version"] = strconv.Itoa(*version)
		}
		return c.print(http.MethodGet, "/api/resources/"+args[1]+"/"+args[2], nil, query)
	default:
		return fmt.Errorf("unknown resources subcommand %q", args[0])
	}
}

// expectVersion resolves the CAS version: the flag when given, else the
// version of the order as it stands now.
func (c *cliClient) expectVersion(id string, expected int64) (int64, error) {
	if expected > 0 {
		return expected, nil
	}
	status, answer, err := c.call(http.MethodGet, "/api/work-orders/"+id, nil, nil)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, apiError(status, answer)
	}
	order, ok := answer["workOrder"].(map[string]any)
	if !ok {
		return 0, fmt.Errorf("the platform answered no work order")
	}
	version, ok := order["version"].(float64)
	if !ok {
		return 0, fmt.Errorf("the platform answered no version")
	}
	return int64(version), nil
}

// call performs one API call and decodes the JSON answer.
func (c *cliClient) call(method, path string, body any, query map[string]string) (int, map[string]any, error) {
	target := c.server + path
	if len(query) > 0 {
		values := url.Values{}
		for key, value := range query {
			values.Set(key, value)
		}
		target += "?" + values.Encode()
	}
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		payload = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, target, payload)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.header != "" {
		if strings.HasPrefix(c.header, "Bearer ") {
			request.Header.Set("Authorization", c.header)
		} else {
			request.Header.Set("Cookie", c.header)
		}
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 32<<20))
	if err != nil {
		return 0, nil, err
	}
	answer := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &answer); err != nil {
			return response.StatusCode, map[string]any{"raw": string(raw)}, nil
		}
	}
	return response.StatusCode, answer, nil
}

// print performs one API call and writes the pretty-printed answer.
func (c *cliClient) print(method, path string, body any, query map[string]string) error {
	status, answer, err := c.call(method, path, body, query)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return apiError(status, answer)
	}
	raw, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, string(raw))
	return nil
}

// apiError renders a non-2xx answer.
func apiError(status int, answer map[string]any) error {
	if message, ok := answer["error"].(string); ok && message != "" {
		return fmt.Errorf("the platform refused (%d): %s", status, message)
	}
	raw, _ := json.Marshal(answer)
	return fmt.Errorf("the platform refused (%d): %s", status, raw)
}

// repeatedFlag collects a repeatable string flag.
type repeatedFlag []string

func (f *repeatedFlag) String() string { return strings.Join(*f, ",") }
func (f *repeatedFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// parseAcceptanceFlags reads id=pass / id=fail:note into acceptance results.
func parseAcceptanceFlags(flags []string) ([]map[string]any, error) {
	results := make([]map[string]any, 0, len(flags))
	for _, raw := range flags {
		id, verdictNote, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("bad --acceptance %q: want id=pass or id=fail:note", raw)
		}
		verdict, note, _ := strings.Cut(verdictNote, ":")
		if verdict != "pass" && verdict != "fail" {
			return nil, fmt.Errorf("bad --acceptance %q: verdict must be pass or fail", raw)
		}
		result := map[string]any{"acceptanceId": strings.TrimSpace(id), "verdict": verdict}
		if note != "" {
			result["note"] = note
		}
		results = append(results, result)
	}
	return results, nil
}

// idAndFlags parses a subcommand of the form `<id> [flags]`.
func idAndFlags(args []string, flags *flag.FlagSet) (string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", fmt.Errorf("a work order id comes first")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return "", err
	}
	return args[0], nil
}

// oneArg parses a subcommand of the form `<id>`.
func oneArg(args []string, usage string) (string, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return "", fmt.Errorf("usage: %s", usage)
	}
	return args[0], nil
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// cliCredentialsPath locates the credential file: LOOPLITE_CONFIG_DIR when
// set (tests, agent workspaces), else the user config directory.
func cliCredentialsPath() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("LOOPLITE_CONFIG_DIR")); dir != "" {
		return filepath.Join(dir, "credentials.json"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "looplite", "credentials.json"), nil
}

// readCLICredentials loads the stored credential; a missing file is no error.
func readCLICredentials() (cliCredentials, error) {
	var credentials cliCredentials
	path, err := cliCredentialsPath()
	if err != nil {
		return credentials, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return credentials, err
	}
	if err := json.Unmarshal(raw, &credentials); err != nil {
		return credentials, fmt.Errorf("credentials file %s does not parse: %w", path, err)
	}
	return credentials, nil
}

// writeCLICredentials stores the credential readable by its owner only.
func writeCLICredentials(credentials cliCredentials) error {
	path, err := cliCredentialsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(credentials, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
