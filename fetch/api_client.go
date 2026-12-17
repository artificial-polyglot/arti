package fetch

import (
	"context"
	"io"
	"net/http"
	"strings"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/secret"
)

const (
	host = "https://4.dbt.io/api/"
)

func httpGetStrict(ctx context.Context, url string, desc string) ([]byte, *log.Status) {
	return httpGet(ctx, url, false, desc)
}

func httpGet(ctx context.Context, url string, ok403 bool, desc string) ([]byte, *log.Status) {
	var body []byte
	if strings.Contains(url, host) {
		url += `&limit=100000&key=` + secret.Get(secret.FCBHDBPKey)
	}
	resp, err := http.Get(url)
	if err != nil {
		return body, log.Error(ctx, 503, err, "HTTP GET failed for:", desc)
	}
	defer resp.Body.Close()
	if ok403 && resp.StatusCode == 403 {
		var status log.Status
		status.Status = 403
		return body, &status
	}
	if resp.Status[0] != '2' {
		return body, log.ErrorNoErr(ctx, resp.StatusCode, resp.Status, desc)
	}
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return body, log.Error(ctx, resp.StatusCode, err, "Error reading DBP API response for:", desc)
	}
	return body, nil
}
