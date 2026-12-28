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

func TestQuarkLoggedInShareNoSaveDirectDownloadSkipsTransfer(t *testing.T) {
	transferCalled := false
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "/file/sort"), strings.Contains(req.URL.Path, "/share/sharepage/save"):
					transferCalled = true
					return jsonResp(200, `{"status":200,"code":0}`), nil
				case strings.Contains(req.URL.Path, "/file/download"):
					if req.Header.Get("Cookie") == "" {
						t.Fatalf("expected logged-in Cookie on direct share download")
					}
					raw, _ := io.ReadAll(req.Body)
					var body struct {
						FIDs      []string `json:"fids"`
						FIDsToken []string `json:"fids_token"`
						PwdID     string   `json:"pwd_id"`
						Stoken    string   `json:"stoken"`
					}
					_ = json.Unmarshal(raw, &body)
					if len(body.FIDs) != 1 || body.FIDs[0] != "share_fid_direct" || body.PwdID != "pwd123" || body.Stoken != "stoken456" {
						t.Fatalf("unexpected direct share payload: %s", string(raw))
					}
					resp := jsonResp(200, `{"status":200,"code":0,"data":[{"download_url":"https://dl-nosave.example.com/big.mkv","size":2147483648}]}`)
					resp.Header.Add("Set-Cookie", "__puus=fresh_nosave_puus; Path=/")
					return resp, nil
				default:
					return jsonResp(200, `{"code":0}`), nil
				}
			}),
		},
	}
	dlURL, hdrs, err := r.ResolveDownloadLink(context.Background(), "__pus=aaa; __puus=old", ResolvedItem{
		ID:         "share_fid_direct",
		Name:       "big.mkv",
		Platform:   "quark",
		Size:       2 * 1024 * 1024 * 1024,
		ShareID:    "pwd123",
		ShareToken: "stoken456",
		FIDToken:   "ftok789",
	})
	if err != nil {
		t.Fatalf("expected direct no-save download to succeed, got: %v", err)
	}
	if transferCalled {
		t.Fatalf("expected zero temp-save API calls when no-save direct download succeeds")
	}
	if dlURL != "https://dl-nosave.example.com/big.mkv" {
		t.Fatalf("unexpected url: %q", dlURL)
	}
	if !strings.Contains(hdrs["Cookie"], "__puus=fresh_nosave_puus") {
		t.Fatalf("expected refreshed __puus cookie, got %q", hdrs["Cookie"])
	}
}

func TestQuarkLoggedInTransferSpaceFullFallsBackToGuestForSmallFiles(t *testing.T) {
	var usedCookieOnDownload string
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "/file/sort"):
					return jsonResp(200, `{"status":200,"code":0,"data":{"list":[{"fid":"temp_dir_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
				case strings.Contains(req.URL.Path, "/share/sharepage/save"):
					return jsonResp(200, `{"status":200,"code":32003,"message":"空间不足"}`), nil
				case strings.Contains(req.URL.Path, "/file/download"):
					// 登录态免保存被拒（模拟服务端要求转存），仅放行后续游客降级请求
					if req.Header.Get("Cookie") != "" {
						return jsonResp(200, `{"status":200,"code":23018,"message":"need save"}`), nil
					}
					usedCookieOnDownload = req.Header.Get("Cookie")
					resp := jsonResp(200, `{"code":0,"data":[{"download_url":"https://dl-guest.example.com/small.bin","size":1048576}]}`)
					resp.Header.Add("Set-Cookie", "__pugs=guest_pugs_123; Path=/")
					return resp, nil
				default:
					return jsonResp(200, `{"code":0}`), nil
				}
			}),
		},
	}

	dlURL, hdrs, err := r.ResolveDownloadLink(context.Background(), "__pus=aaa; __puus=bbb", ResolvedItem{
		ID:         "share_fid_small",
		Name:       "small.bin",
		Platform:   "quark",
		Size:       10 * 1024 * 1024,
		ShareID:    "pwd123",
		ShareToken: "stoken456",
		FIDToken:   "ftok789",
	})
	if err != nil {
		t.Fatalf("expected guest fallback to succeed, got error: %v", err)
	}
	if usedCookieOnDownload != "" {
		t.Fatalf("expected guest download request to omit user Cookie, got %q", usedCookieOnDownload)
	}
	if dlURL != "https://dl-guest.example.com/small.bin" {
		t.Fatalf("unexpected fallback url: %q", dlURL)
	}
	if hdrs["Cookie"] != "__pugs=guest_pugs_123" {
		t.Fatalf("expected guest __pugs cookie, got %q", hdrs["Cookie"])
	}
}

func TestQuarkLoggedInTransferSpaceFullShowsClearHintForLargeFileAndUC(t *testing.T) {
	makeResolver := func() *Resolver {
		return &Resolver{
			Client: &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					switch {
					case strings.Contains(req.URL.Path, "/file/sort"):
						return jsonResp(200, `{"status":200,"code":0,"data":{"list":[{"fid":"temp_dir_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
					case strings.Contains(req.URL.Path, "/share/sharepage/save"):
						return jsonResp(200, `{"status":200,"code":32003,"message":"空间不足"}`), nil
					case strings.Contains(req.URL.Path, "/file/download"):
						// 夸克登录态免保存尝试返回需转存，但绝不应再触发游客降级下载
						if req.Header.Get("Cookie") != "" {
							return jsonResp(200, `{"status":200,"code":23018,"message":"need save"}`), nil
						}
						t.Fatalf("should not call guest download when transfer failed without guest fallback")
						return nil, nil
					default:
						return jsonResp(200, `{"code":0}`), nil
					}
				}),
			},
		}
	}

	_, _, err := makeResolver().ResolveDownloadLink(context.Background(), "__pus=aaa", ResolvedItem{
		ID:         "share_fid_large",
		Name:       "large.zip",
		Platform:   "quark",
		Size:       60 * 1024 * 1024,
		ShareID:    "pwd123",
		ShareToken: "stoken456",
		FIDToken:   "ftok789",
	})
	if err == nil || !strings.Contains(err.Error(), "清理夸克网盘空间") || !strings.Contains(err.Error(), "50MB") {
		t.Fatalf("expected clear quark space full hint, got: %v", err)
	}

	_, _, err = makeResolver().ResolveDownloadLink(context.Background(), "__pus=aaa", ResolvedItem{
		ID:         "share_fid_uc",
		Name:       "small.zip",
		Platform:   "uc",
		Size:       1024,
		ShareID:    "pwd123",
		ShareToken: "stoken456",
		FIDToken:   "ftok789",
	})
	if err == nil || !strings.Contains(err.Error(), "清理UC网盘空间") {
		t.Fatalf("expected clear UC space full hint, got: %v", err)
	}
}

func TestCleanupQuarkUCStaleTempDirs(t *testing.T) {
	t.Run("removes stale subdirs and empty shell", func(t *testing.T) {
		var deletedBatches [][]string
		r := &Resolver{
			Client: &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					switch {
					case strings.Contains(req.URL.Path, "/file/sort"):
						pdir := req.URL.Query().Get("pdir_fid")
						if pdir == "0" {
							return jsonResp(200, `{"code":0,"data":{"list":[{"fid":"base_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
						}
						if pdir == "base_01" {
							return jsonResp(200, `{"code":0,"data":{"list":[{"fid":"sub_1","file_name":"tr_111","dir":true},{"fid":"sub_2","file_name":"tr_222","dir":true}]}}`), nil
						}
					case strings.Contains(req.URL.Path, "/file/delete"):
						raw, _ := io.ReadAll(req.Body)
						var body struct {
							Filelist []string `json:"filelist"`
						}
						_ = json.Unmarshal(raw, &body)
						deletedBatches = append(deletedBatches, body.Filelist)
						return jsonResp(200, `{"code":0}`), nil
					}
					return jsonResp(200, `{"code":0}`), nil
				}),
			},
		}

		cleaned := r.CleanupQuarkUCStaleTempDirs(context.Background(), "quark", "__pus=aaa")
		if cleaned != 2 {
			t.Fatalf("expected 2 cleaned stale dirs, got %d", cleaned)
		}
		if len(deletedBatches) != 2 {
			t.Fatalf("expected 2 delete calls (subdirs + empty shell), got %v", deletedBatches)
		}
		if strings.Join(deletedBatches[0], ",") != "sub_1,sub_2" {
			t.Fatalf("expected stale subdirs deleted first, got %v", deletedBatches[0])
		}
		if strings.Join(deletedBatches[1], ",") != "base_01" {
			t.Fatalf("expected empty base shell deleted second, got %v", deletedBatches[1])
		}
	})

	t.Run("keeps shell dir when non-temp item remains", func(t *testing.T) {
		var deletedBatches [][]string
		r := &Resolver{
			Client: &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					switch {
					case strings.Contains(req.URL.Path, "/file/sort"):
						pdir := req.URL.Query().Get("pdir_fid")
						if pdir == "0" {
							return jsonResp(200, `{"code":0,"data":{"list":[{"fid":"base_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
						}
						if pdir == "base_01" {
							return jsonResp(200, `{"code":0,"data":{"list":[{"fid":"sub_1","file_name":"tr_111","dir":true},{"fid":"user_file","file_name":"keep.txt","dir":false}]}}`), nil
						}
					case strings.Contains(req.URL.Path, "/file/delete"):
						raw, _ := io.ReadAll(req.Body)
						var body struct {
							Filelist []string `json:"filelist"`
						}
						_ = json.Unmarshal(raw, &body)
						deletedBatches = append(deletedBatches, body.Filelist)
						return jsonResp(200, `{"code":0}`), nil
					}
					return jsonResp(200, `{"code":0}`), nil
				}),
			},
		}

		cleaned := r.CleanupQuarkUCStaleTempDirs(context.Background(), "uc", "__pus=aaa")
		if cleaned != 1 {
			t.Fatalf("expected 1 cleaned stale dir, got %d", cleaned)
		}
		if len(deletedBatches) != 1 || strings.Join(deletedBatches[0], ",") != "sub_1" {
			t.Fatalf("expected only stale subdir deleted, got %v", deletedBatches)
		}
	})
}

func TestQuarkDownloadFailureCleansUpTempTransferImmediately(t *testing.T) {
	var deleted []string
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "/file/sort"):
					if req.URL.Query().Get("pdir_fid") == "temp_dir_01" {
						return jsonResp(200, `{"status":200,"data":{"list":[]}}`), nil
					}
					return jsonResp(200, `{"status":200,"data":{"list":[{"fid":"temp_dir_01","file_name":"YunGet临时转存","dir":true}]}}`), nil
				case strings.Contains(req.URL.Path, "/file") && req.Method == http.MethodPost && !strings.Contains(req.URL.Path, "/download") && !strings.Contains(req.URL.Path, "/delete"):
					return jsonResp(200, `{"status":200,"code":0,"data":{"fid":"sub_temp_777"}}`), nil
				case strings.Contains(req.URL.Path, "/share/sharepage/save"):
					return jsonResp(200, `{"status":200,"code":0,"data":{"task_id":"task_fail_dl"}}`), nil
				case strings.Contains(req.URL.Path, "/clouddrive/task"):
					return jsonResp(200, `{"status":200,"data":{"status":2,"finished_at":1700000000,"save_as":{"save_as_top_fids":["saved_fid_777"]}}}`), nil
				case strings.Contains(req.URL.Path, "/file/download"):
					return jsonResp(200, `{"status":200,"code":41008,"message":"rate limited"}`), nil
				case strings.Contains(req.URL.Path, "/file/delete"):
					raw, _ := io.ReadAll(req.Body)
					var body struct {
						Filelist []string `json:"filelist"`
					}
					_ = json.Unmarshal(raw, &body)
					deleted = append(deleted, body.Filelist...)
					return jsonResp(200, `{"code":0}`), nil
				default:
					return jsonResp(200, `{"code":0}`), nil
				}
			}),
		},
	}

	_, _, err := r.ResolveDownloadLink(context.Background(), "__pus=aaa; __puus=bbb", ResolvedItem{
		ID:         "share_fid_1",
		Name:       "big.zip",
		Platform:   "quark",
		Size:       200 * 1024 * 1024,
		ShareID:    "pwd123",
		ShareToken: "stoken456",
		FIDToken:   "ftok789",
	})
	if err == nil {
		t.Fatalf("expected download link error")
	}
	joined := strings.Join(deleted, ",")
	if !strings.Contains(joined, "sub_temp_777") && !strings.Contains(joined, "saved_fid_777") {
		t.Fatalf("expected immediate cleanup of temp transfer on download failure, got deleted=%v", deleted)
	}
}
