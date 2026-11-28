package httpServer

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type ErrorResponse struct {
	Message string `json:"message" example:"status bad request"`
}

func setContentTypeJsonHeader(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
}

func jsonErrorResponse(w http.ResponseWriter, status int, err error) {
	er := ErrorResponse{
		Message: err.Error(),
	}
	jsonBytes, _ := json.Marshal(er)
	setContentTypeJsonHeader(w)
	w.WriteHeader(status)
	writeLogError(w, jsonBytes)

}

func sendNotModified(w http.ResponseWriter, r *http.Request, etag string) (sent bool) {
	ifNoneMatch := r.Header.Get("If-None-Match")
	if len(ifNoneMatch) < 1 {
		return false
	}

	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag {
			w.WriteHeader(http.StatusNotModified)
			return true
		}
	}

	return false
}

func jsonGetResponse(w http.ResponseWriter, r *http.Request, obj any) {
	jsonBytes, err := json.Marshal(obj)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	hash := md5.Sum(jsonBytes)
	etag := `"` + hex.EncodeToString(hash[:]) + `"`

	if sendNotModified(w, r, etag) {
		return
	}

	w.Header().Set("ETag", "W/"+etag)
	setContentTypeJsonHeader(w)
	w.WriteHeader(http.StatusOK)
	writeLogError(w, jsonBytes)
}

func setCacheControl(w http.ResponseWriter, maxAge time.Duration, public bool) {
	if maxAge < 0 {
		maxAge = 0
	}
	scope := "private"
	if public {
		scope = "public"
	}
	maxAgeSeconds := int(maxAge.Seconds()) // floor given duration to next lower second
	w.Header().Set("Cache-Control", fmt.Sprintf("%s, max-age=%d", scope, maxAgeSeconds))
}

func writeLogError(w http.ResponseWriter, data []byte) {
	_, err := w.Write(data)
	if err != nil {
		log.Printf("httpServer: error writing response: %s", err)
	}
}
