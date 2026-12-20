package replay

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/zzqDeco/shadiff/internal/model"
)

// TransformConfig holds the request transformation configuration
type TransformConfig struct {
	TargetBaseURL  string            // target service URL
	HeaderOverride map[string]string // headers to override
	HeaderRemove   []string          // headers to remove
}

// Transform transforms a recorded request to adapt it for the replay target
func Transform(req model.HTTPRequest, cfg TransformConfig) *http.Request {
	var body io.ReadCloser = http.NoBody
	if len(req.Body) > 0 {
		body = io.NopCloser(bytes.NewReader(req.Body))
	}
	return TransformWithBody(req, cfg, body, int64(len(req.Body)))
}

// TransformWithBody transforms a recorded request and injects the provided body reader.
func TransformWithBody(req model.HTTPRequest, cfg TransformConfig, body io.ReadCloser, contentLength int64) *http.Request {
	targetURL, err := buildTargetURL(cfg.TargetBaseURL, req.Path, req.Query)
	if err != nil {
		if body != nil {
			_ = body.Close()
		}
		return nil
	}

	httpReq, err := http.NewRequest(req.Method, targetURL, nil)
	if err != nil {
		if body != nil {
			_ = body.Close()
		}
		return nil
	}
	if body == nil {
		body = http.NoBody
	}
	httpReq.Body = body
	httpReq.ContentLength = contentLength

	// Copy original headers
	for k, vs := range req.Headers {
		for _, v := range vs {
			httpReq.Header.Add(k, v)
		}
	}

	// Remove specified headers
	for _, h := range cfg.HeaderRemove {
		httpReq.Header.Del(h)
	}

	// Override specified headers
	for k, v := range cfg.HeaderOverride {
		httpReq.Header.Set(k, v)
	}

	// Remove proxy-related headers
	httpReq.Header.Del("X-Forwarded-For")
	httpReq.Header.Del("X-Forwarded-Host")
	httpReq.Header.Del("X-Forwarded-Proto")

	return httpReq
}

func buildTargetURL(baseURLStr, reqPath, reqQuery string) (string, error) {
	baseURL, err := url.Parse(baseURLStr)
	if err != nil {
		return "", err
	}
	target := *baseURL
	target.Path = joinURLPath(baseURL.Path, reqPath)
	target.RawPath = ""
	if reqQuery != "" {
		target.RawQuery = reqQuery
	}
	return target.String(), nil
}

func joinURLPath(basePath, reqPath string) string {
	trimmedBase := strings.TrimRight(basePath, "/")
	trimmedReq := strings.TrimLeft(reqPath, "/")
	if trimmedReq == "" {
		if trimmedBase == "" {
			return "/"
		}
		return trimmedBase + "/"
	}
	return trimmedBase + "/" + trimmedReq
}
