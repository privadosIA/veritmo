package chatbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// Error is what the service refused with, as it says it (`{"error": {"code", "message"}}`).
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("the Chatbox service answered %d (%s): %s", e.Status, e.Code, e.Message)
}

// VoiceError is a voice that cannot be spoken: it is not in the library (Missing) or its engine has no models.
type VoiceError struct {
	Msg     string
	Missing bool
}

func (e *VoiceError) Error() string { return e.Msg }

// Info is a voice of the library as the service lists it.
type Info struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Language      string    `json:"language"`
	Engine        string    `json:"engine"`
	Valid         bool      `json:"valid"`
	Problems      []Problem `json:"problems"`
	HasTranscript bool      `json:"has_transcript"`
}

// Problem is what is wrong with an invalid voice.
type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// EngineInfo is an engine of the service: whether its models are in place and what it speaks.
type EngineInfo struct {
	Name       string   `json:"name"`
	Available  bool     `json:"available"`
	Reason     string   `json:"reason,omitempty"`
	Languages  []string `json:"languages"`
	SampleRate int      `json:"sample_rate"`
}

// Client talks to a running service on this machine.
type Client struct {
	// BaseURL is http://127.0.0.1:<port>; Token the admin token the writes need.
	BaseURL string
	Token   string
	HTTP    *http.Client
	// BusyRetries and BusyWait are how often a full queue (429) is retried and how long it waits between tries (5 and 3 s when zero).
	BusyRetries int
	BusyWait    time.Duration
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{}
}

func (c *Client) do(ctx context.Context, method, path, contentType string, body io.Reader, auth bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth && c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("the Chatbox service does not answer (%s): %w", c.BaseURL, err)
	}
	return resp, nil
}

// refused reads the error of an answer that is not a success.
func refused(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	e := &Error{Status: resp.StatusCode}
	if json.Unmarshal(data, &body) == nil && body.Error.Message != "" {
		e.Code, e.Message = body.Error.Code, body.Error.Message
	} else {
		e.Message = strings.TrimSpace(string(data))
	}
	return e
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := c.do(ctx, http.MethodGet, path, "", nil, false)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return refused(resp)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

// Voices lists the library, invalid voices included.
func (c *Client) Voices(ctx context.Context) ([]Info, error) {
	var out []Info
	return out, c.getJSON(ctx, "/voices", &out)
}

// Engines lists the engines of the service and whether each has its models.
func (c *Client) Engines(ctx context.Context) ([]EngineInfo, error) {
	var out []EngineInfo
	return out, c.getJSON(ctx, "/engines", &out)
}

// speechTimeout bounds one line: a long line on the processor takes minutes.
const speechTimeout = 20 * time.Minute

// Speak says text with a voice of the library (the engine "" is the voice's own) and returns the WAV. The same seed gives the same speech; a full queue
// is retried a few times before it is reported.
func (c *Client) Speak(ctx context.Context, voice, engine, text string, seed uint64) ([]byte, error) {
	body := map[string]any{"text": text, "voice": voice, "seed": seed}
	if engine != "" {
		body["engine"] = engine
	}
	payload, _ := json.Marshal(body)
	retries, wait := c.BusyRetries, c.BusyWait
	if retries == 0 {
		retries = 5
	}
	if wait == 0 {
		wait = 3 * time.Second
	}
	for try := 0; ; try++ {
		wav, err := c.speakOnce(ctx, payload)
		var e *Error
		if errors.As(err, &e) && e.Status == http.StatusTooManyRequests && try < retries {
			select {
			case <-time.After(wait):
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return wav, err
	}
}

func (c *Client) speakOnce(ctx context.Context, payload []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, speechTimeout)
	defer cancel()
	resp, err := c.do(ctx, http.MethodPost, "/speech", "application/json", bytes.NewReader(payload), false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, refused(resp)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}

// Upload is a voice to create or replace: its clip is a WAV of 3 to 30 seconds.
type Upload struct {
	ID, Name, Language, Engine, Transcript string
	Clip                                   []byte
}

// PutVoice creates the voice or replaces it (the service needs the admin token for it).
func (c *Client) PutVoice(ctx context.Context, u Upload) (Info, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range map[string]string{"name": u.Name, "language": u.Language, "engine": u.Engine, "transcript": u.Transcript} {
		if v == "" {
			continue
		}
		if err := mw.WriteField(k, v); err != nil {
			return Info{}, err
		}
	}
	fw, err := mw.CreateFormFile("clip", "reference.wav")
	if err != nil {
		return Info{}, err
	}
	if _, err := fw.Write(u.Clip); err != nil {
		return Info{}, err
	}
	if err := mw.Close(); err != nil {
		return Info{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	resp, err := c.do(ctx, http.MethodPut, "/voices/"+u.ID, mw.FormDataContentType(), &buf, true)
	if err != nil {
		return Info{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return Info{}, refused(resp)
	}
	var out Info
	return out, json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
}

// DeleteVoice removes a voice and its clip.
func (c *Client) DeleteVoice(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := c.do(ctx, http.MethodDelete, "/voices/"+id, "", nil, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return refused(resp)
	}
	return nil
}
