package proxy

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func StreamResponse(w http.ResponseWriter, resp *http.Response) (*Usage, error) {
	// Copy response headers
	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	contentType := resp.Header.Get("Content-Type")
	usage := &Usage{}

	if strings.Contains(contentType, "text/event-stream") {
		return streamSSE(w, resp.Body, usage)
	}
	return streamJSON(w, resp.Body, usage)
}

func streamSSE(w http.ResponseWriter, body io.Reader, usage *Usage) (*Usage, error) {
	flusher, canFlush := w.(http.Flusher)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		// Extract usage from SSE data lines
		if strings.HasPrefix(line, "data: ") {
			data := line[6:]
			extractUsage(data, usage)
		}

		w.Write([]byte(line + "\n"))
		if canFlush && (line == "" || strings.HasPrefix(line, "data: ")) {
			flusher.Flush()
		}
	}

	if err := scanner.Err(); err != nil {
		return usage, err
	}
	return usage, nil
}

func streamJSON(w http.ResponseWriter, body io.Reader, usage *Usage) (*Usage, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return usage, err
	}

	// Try to extract usage from JSON response
	var msg struct {
		Usage *Usage `json:"usage"`
	}
	json.Unmarshal(data, &msg)
	if msg.Usage != nil {
		*usage = *msg.Usage
	}

	w.Write(data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	return usage, nil
}

func extractUsage(data string, usage *Usage) {
	// message_start contains input_tokens
	var evt struct {
		Type    string `json:"type"`
		Message *struct {
			Usage *Usage `json:"usage"`
		} `json:"message"`
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(data), &evt); err != nil {
		return
	}
	if evt.Message != nil && evt.Message.Usage != nil {
		if evt.Message.Usage.InputTokens > 0 {
			usage.InputTokens = evt.Message.Usage.InputTokens
		}
		if evt.Message.Usage.OutputTokens > 0 {
			usage.OutputTokens = evt.Message.Usage.OutputTokens
		}
	}
	// message_delta contains output_tokens
	if evt.Usage != nil {
		if evt.Usage.OutputTokens > 0 {
			usage.OutputTokens = evt.Usage.OutputTokens
		}
		if evt.Usage.InputTokens > 0 {
			usage.InputTokens = evt.Usage.InputTokens
		}
	}
}
