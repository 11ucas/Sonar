package s3

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestLiveS3(t *testing.T) {
	for _, vendor := range []string{"AWS", "R2"} {
		t.Run(vendor, func(t *testing.T) {
			env := "SONAR_S3_TEST_" + vendor + "_"
			bucket := os.Getenv(env + "BUCKET")
			if bucket == "" {
				t.Skip("set " + env + "BUCKET to enable a live test against a disposable test bucket")
			}
			region := os.Getenv(env + "REGION")
			endpoint := os.Getenv(env + "ENDPOINT")
			if vendor == "R2" {
				if endpoint == "" {
					t.Fatal(env + "ENDPOINT is required")
				}
				if region == "" {
					region = "auto"
				}
			} else if region == "" {
				region = "us-east-1"
			}
			creds := &Credentials{
				AccessKey:    os.Getenv(env + "ACCESS_KEY"),
				SecretKey:    os.Getenv(env + "SECRET_KEY"),
				SessionToken: os.Getenv(env + "SESSION_TOKEN"),
			}
			cfg := Config{
				ID: "s3-test", Bucket: bucket, Prefix: "sonar-test/" + rand.Text() + "/", Region: region,
				Endpoint: endpoint, Profile: os.Getenv(env + "PROFILE"), PathStyle: vendor == "R2" || os.Getenv(env+"PATH_STYLE") == "1",
				ConditionalWrites: true, Manual: creds.AccessKey != "" || creds.SecretKey != "",
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			p, err := New(ctx, cfg, creds)
			if err != nil {
				t.Fatal(err)
			}
			if err = p.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			folder, _ := Child("/", "test", true)
			object, _ := Child("/", "test", false)
			big, _ := Child(folder, "multi%+雪.txt", false)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				for _, target := range []string{big, object, folder} {
					if err := p.DeletePermanent(ctx, target); err != nil {
						t.Errorf("cleanup %q: %v", DisplayPath(target), err)
					}
				}
			})
			if err := p.Mkdir(ctx, folder); err != nil {
				t.Fatal(err)
			}
			if err := p.Upload(ctx, object, strings.NewReader("abcde"), 5, "", nil); err != nil {
				t.Fatal(err)
			}
			page, _, err := p.ListPage(ctx, "/", "")
			if err != nil || len(page) != 2 {
				t.Fatalf("entries=%v, err=%v", page, err)
			}
			body, total, err := p.OpenRead(ctx, object, provider.ReadRange{Offset: 1, Length: 3})
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(body)
			body.Close()
			if err != nil || total != 5 || string(data) != "bcd" {
				t.Fatalf("downloaded %q of %d, err=%v", data, total, err)
			}
			etag, err := p.ObjectETag(ctx, object)
			if err != nil || etag == "" {
				t.Fatalf("etag missing: %v", err)
			}
			if err := p.Upload(ctx, object, strings.NewReader("xyz"), 3, etag, nil); err != nil {
				t.Fatal(err)
			}
			if err := p.Upload(ctx, object, strings.NewReader("stale"), 5, etag, nil); !errors.Is(err, provider.ErrConflict) {
				t.Fatalf("wanted overwrite conflict, got %v", err)
			}
			data = make([]byte, (16<<20)+1)
			if err := p.Upload(ctx, big, bytes.NewReader(data), int64(len(data)), "", nil); err != nil {
				t.Fatal(err)
			}
			if err := p.DeletePermanent(ctx, folder); !errors.Is(err, ErrNotEmpty) {
				t.Fatalf("wanted nonempty error, got %v", err)
			}
		})
	}
}
