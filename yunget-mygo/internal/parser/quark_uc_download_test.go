package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQuarkAndUCShareDownloadSavesToTempDirFirst(t *testing.T) {
	for _, plat := range []string{"quark", "uc"} {
		t.Run(plat, func(t *testing.T) {
			var downloadedFID string
			r := &Resolver{
				Client: &http.Client{
					Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
						switch {
						case strings.Contains(req.URL.Path, "/file/sort"):
							return jsonResp(200, `{"status":200,"data":{"list":[{"fid":"temp_dir_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
						case strings.Contains(req.URL.Path, "/share/sharepage/save"):
							return jsonResp(200, `{"status":200,"code":0,"data":{"task_id":"task_abc"}}`), nil
						case strings.Contains(req.URL.Path, "/clouddrive/task"):
							return jsonResp(200, `{"status":200,"data":{"status":2,"finished_at":1700000000,"save_as":{"save_as_top_fids":["saved_own_fid_999"]}}}`), nil
						case strings.Contains(req.URL.Path, "/file/download"):
							raw, _ := io.ReadAll(req.Body)
							var body struct {
								FIDs []string `json:"fids"`
							}
							_ = json.Unmarshal(raw, &body)
							if len(body.FIDs) > 0 {
								downloadedFID = body.FIDs[0]
							}
							if downloadedFID != "saved_own_fid_999" {
								return jsonResp(200, `{"code":21001,"message":"file not found"}`), nil
							}
							resp := jsonResp(200, `{"code":0,"data":[{"download_url":"https://dl-cdn.example.com/file.zip"}]}`)
							resp.Header.Add("Set-Cookie", "__puus=refreshed_puus_val; Path=/")
							return resp, nil
						default:
							return jsonResp(200, `{"code":0}`), nil
						}
					}),
				},
			}

			dlURL, hdrs, err := r.ResolveDownloadLink(context.Background(), "__pus=aaa; __puus=old", ResolvedItem{
				ID:         "share_fid_orig",
				Name:       "demo.zip",
				Platform:   plat,
				ShareID:    "pwd123",
				ShareToken: "stoken456",
				FIDToken:   "ftok789",
			})
			if err != nil {
				t.Fatalf("ResolveDownloadLink(%s) failed: %v", plat, err)
			}
			if downloadedFID != "saved_own_fid_999" {
				t.Fatalf("expected download to use saved temp fid, got %q", downloadedFID)
			}
			if dlURL != "https://dl-cdn.example.com/file.zip" {
				t.Fatalf("unexpected url %q", dlURL)
			}
			if !strings.Contains(hdrs["Cookie"], "__puus=refreshed_puus_val") {
				t.Fatalf("expected refreshed __puus in Cookie header, got %q", hdrs["Cookie"])
			}
		})
	}
}
