// Package genieacs talks to the NBI (northbound interface) of a GenieACS
// server, the TR-069 ACS that runs in its own container. The NBI has no
// authentication, so it must only be reachable from inside the deployment;
// the web UI reaches it through the api, which enforces login and roles.
package genieacs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound is returned when the NBI answers 404 (no such device, preset...).
var ErrNotFound = errors.New("tidak ditemukan di ACS")

// Error is a refusal from the NBI, such as an invalid query or provision script.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("ACS menolak (HTTP %d): %s", e.Status, e.Message) }

// Unavailable wraps failures to reach the NBI at all.
type Unavailable struct{ Err error }

func (e *Unavailable) Error() string { return "ACS tidak dapat dihubungi: " + e.Err.Error() }
func (e *Unavailable) Unwrap() error { return e.Err }

const (
	requestTimeout = 30 * time.Second
	// A task with a connection request waits this long for the device to run
	// it; past that it stays queued for the next inform.
	connectionRequestWait = 5 * time.Second
	maxResponse           = 64 << 20
)

type Client struct {
	base string
	http *http.Client
}

// New returns a client for an NBI such as http://genieacs:7557.
func New(baseURL string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		// Uploads stream large firmware files, so the timeout is per request
		// context, not on the client.
		http: &http.Client{},
	}
}

// do sends a request. A response of 300 or more, including 404, is closed
// and returned as an error.
func (c *Client) do(ctx context.Context, method, path, rawQuery string, body io.Reader, size int64, header http.Header) (*http.Response, error) {
	u := c.base + path
	if rawQuery != "" {
		u += "?" + rawQuery
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	if size >= 0 && body != nil {
		req.ContentLength = size
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Unavailable{err}
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		text := strings.TrimSpace(string(msg))
		if text == "" {
			text = resp.Status
		}
		return nil, &Error{Status: resp.StatusCode, Message: text}
	}
	return resp, nil
}

func (c *Client) call(ctx context.Context, method, path string, query url.Values, body any, out any) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		r = strings.NewReader(string(data))
	}
	resp, err := c.do(ctx, method, path, query.Encode(), r, -1, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(out); err != nil {
			return nil, &Unavailable{fmt.Errorf("respons tidak valid: %w", err)}
		}
	} else {
		io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponse))
	}
	return resp, nil
}

// ListOptions selects documents of a collection. Query is a MongoDB-style
// filter as GenieACS accepts it; nil matches everything.
type ListOptions struct {
	Query      map[string]any
	Projection []string
	Sort       map[string]int
	Skip       int
	Limit      int
}

func (o ListOptions) values() (url.Values, error) {
	v := url.Values{}
	if o.Query != nil {
		q, err := json.Marshal(o.Query)
		if err != nil {
			return nil, err
		}
		v.Set("query", string(q))
	}
	if len(o.Projection) > 0 {
		v.Set("projection", strings.Join(o.Projection, ","))
	}
	if len(o.Sort) > 0 {
		s, err := json.Marshal(o.Sort)
		if err != nil {
			return nil, err
		}
		v.Set("sort", string(s))
	}
	if o.Skip > 0 {
		v.Set("skip", strconv.Itoa(o.Skip))
	}
	if o.Limit > 0 {
		v.Set("limit", strconv.Itoa(o.Limit))
	}
	return v, nil
}

// List returns the documents of a collection (devices, presets, faults...)
// and the total number matching the query, ignoring skip and limit.
func (c *Client) List(ctx context.Context, collection string, opts ListOptions) ([]map[string]any, int, error) {
	v, err := opts.values()
	if err != nil {
		return nil, 0, err
	}
	var docs []map[string]any
	resp, err := c.call(ctx, http.MethodGet, "/"+collection+"/", v, nil, &docs)
	if err != nil {
		return nil, 0, err
	}
	total, err := strconv.Atoi(resp.Header.Get("total"))
	if err != nil {
		total = len(docs)
	}
	return docs, total, nil
}

// Count returns how many documents of a collection match query.
func (c *Client) Count(ctx context.Context, collection string, query map[string]any) (int, error) {
	v, err := ListOptions{Query: query}.values()
	if err != nil {
		return 0, err
	}
	resp, err := c.call(ctx, http.MethodHead, "/"+collection+"/", v, nil, nil)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(resp.Header.Get("total"))
	if err != nil {
		return 0, &Unavailable{errors.New("header total tidak ada")}
	}
	return n, nil
}

// Version checks that the NBI answers and returns the GenieACS version.
func (c *Client) Version(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := c.call(ctx, http.MethodHead, "/devices/", url.Values{"limit": {"1"}}, nil, nil)
	if err != nil {
		return "", err
	}
	return resp.Header.Get("GenieACS-Version"), nil
}

// Device returns the full document of one device.
func (c *Client) Device(ctx context.Context, id string) (map[string]any, error) {
	docs, _, err := c.List(ctx, "devices", ListOptions{Query: map[string]any{"_id": id}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, ErrNotFound
	}
	return docs[0], nil
}

// DeleteDevice removes a device from the ACS. It reappears on its next inform.
func (c *Client) DeleteDevice(ctx context.Context, id string) error {
	_, err := c.call(ctx, http.MethodDelete, "/devices/"+url.PathEscape(id), nil, nil, nil)
	return err
}

// Task is a request to a device, e.g. {"name": "reboot"}. See the GenieACS
// NBI documentation for the names and their fields.
type Task map[string]any

// TaskResult tells whether the device ran the task at once or it is queued
// until the device next contacts the ACS (Reason says why, e.g. offline).
type TaskResult struct {
	Done   bool   `json:"done"`
	Reason string `json:"reason,omitempty"`
	Task   Task   `json:"task"`
}

// PushTask queues a task and asks the device to connect now (connection
// request). It waits a few seconds for the device to run it.
func (c *Client) PushTask(ctx context.Context, deviceID string, task Task) (TaskResult, error) {
	v := url.Values{"timeout": {strconv.Itoa(int(connectionRequestWait / time.Millisecond))}}
	data, err := json.Marshal(task)
	if err != nil {
		return TaskResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// connection_request is a flag without a value.
	resp, err := c.do(ctx, http.MethodPost, "/devices/"+url.PathEscape(deviceID)+"/tasks", v.Encode()+"&connection_request",
		strings.NewReader(string(data)), int64(len(data)), nil)
	if err != nil {
		return TaskResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	res := TaskResult{Done: resp.StatusCode == http.StatusOK}
	_ = json.Unmarshal(body, &res.Task)
	if !res.Done {
		// The NBI puts the reason in the status line: "202 Device is offline".
		res.Reason = strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
	}
	return res, nil
}

// DeleteTask cancels a queued task.
func (c *Client) DeleteTask(ctx context.Context, id string) error {
	_, err := c.call(ctx, http.MethodDelete, "/tasks/"+url.PathEscape(id), nil, nil, nil)
	return err
}

// RetryTask clears the fault of a task so it runs again.
func (c *Client) RetryTask(ctx context.Context, id string) error {
	_, err := c.call(ctx, http.MethodPost, "/tasks/"+url.PathEscape(id)+"/retry", nil, nil, nil)
	return err
}

func (c *Client) AddTag(ctx context.Context, deviceID, tag string) error {
	_, err := c.call(ctx, http.MethodPost, "/devices/"+url.PathEscape(deviceID)+"/tags/"+url.PathEscape(tag), nil, nil, nil)
	return err
}

func (c *Client) RemoveTag(ctx context.Context, deviceID, tag string) error {
	_, err := c.call(ctx, http.MethodDelete, "/devices/"+url.PathEscape(deviceID)+"/tags/"+url.PathEscape(tag), nil, nil, nil)
	return err
}

// DeleteFault removes a fault, which lets the provisions that failed run again.
func (c *Client) DeleteFault(ctx context.Context, id string) error {
	_, err := c.call(ctx, http.MethodDelete, "/faults/"+url.PathEscape(id), nil, nil, nil)
	return err
}

// PutPreset creates or replaces a preset; preset is its JSON document.
func (c *Client) PutPreset(ctx context.Context, name string, preset map[string]any) error {
	_, err := c.call(ctx, http.MethodPut, "/presets/"+url.PathEscape(name), nil, preset, nil)
	return err
}

// PutScript stores a provision or virtual parameter script. The NBI refuses a
// script that does not parse.
func (c *Client) PutScript(ctx context.Context, collection, name, script string) error {
	_, err := c.call(ctx, http.MethodPut, "/"+collection+"/"+url.PathEscape(name), nil, script, nil)
	return err
}

// Delete removes a document (preset, provision, virtual parameter, file) by name.
func (c *Client) Delete(ctx context.Context, collection, name string) error {
	_, err := c.call(ctx, http.MethodDelete, "/"+collection+"/"+url.PathEscape(name), nil, nil, nil)
	return err
}

// FileMeta describes a file served to devices by genieacs-fs.
type FileMeta struct {
	FileType     string
	OUI          string
	ProductClass string
	Version      string
}

// PutFile uploads a file (firmware, config) that devices download from the
// ACS file server. body is streamed and may be large.
func (c *Client) PutFile(ctx context.Context, name string, meta FileMeta, body io.Reader, size int64) error {
	h := http.Header{}
	h.Set("fileType", meta.FileType)
	h.Set("oui", meta.OUI)
	h.Set("productClass", meta.ProductClass)
	h.Set("version", meta.Version)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	resp, err := c.do(ctx, http.MethodPut, "/files/"+url.PathEscape(name), "", body, size, h)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
