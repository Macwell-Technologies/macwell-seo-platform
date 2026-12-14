package social

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeSocialStore struct {
	db.Store
	channels []db.SocialChannelRecord
	posts    []db.SocialPostRecord
}

func (f *fakeSocialStore) ListSocialChannels(ctx context.Context, siteID uint64) ([]db.SocialChannelRecord, error) {
	return f.channels, nil
}

func (f *fakeSocialStore) UpdateSocialChannelPublishState(ctx context.Context, siteID uint64, platform, status, errMsg string, publishedAt *time.Time) error {
	for i := range f.channels {
		if f.channels[i].Platform == platform {
			f.channels[i].LastStatus = status
			f.channels[i].LastError = errMsg
			f.channels[i].LastPublishedAt = publishedAt
		}
	}
	return nil
}

func (f *fakeSocialStore) UpdateSocialPost(ctx context.Context, id uint64, status, peerStatus, peerNotes, variantsJSON, resultsJSON string, publishedAt *time.Time) (db.SocialPostRecord, error) {
	for i := range f.posts {
		if f.posts[i].ID == id {
			f.posts[i].Status = status
			f.posts[i].PeerReviewStatus = peerStatus
			f.posts[i].PeerReviewNotes = peerNotes
			if variantsJSON != "" {
				f.posts[i].PlatformVariantsJSON = variantsJSON
			}
			if resultsJSON != "" {
				f.posts[i].PublishResultsJSON = resultsJSON
			}
			f.posts[i].PublishedAt = publishedAt
			return f.posts[i], nil
		}
	}
	return db.SocialPostRecord{}, db.ErrNotFound
}

func TestSocialServiceMultiPlatformPublishAndManualHonesty(t *testing.T) {
	var seenLinkedIn, seenX, seenFacebook, seenIGPub bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/ugcPosts":
			seenLinkedIn = true
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "urn:li:share:999"})
		case r.Method == http.MethodPost && r.URL.Path == "/2/tweets":
			seenX = true
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"id": "tweet123"}})
		case r.Method == http.MethodPost && r.URL.Path == "/page42/feed":
			seenFacebook = true
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "fb_post_1"})
		case r.Method == http.MethodPost && r.URL.Path == "/ig99/media":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "ig_container_1"})
		case r.Method == http.MethodPost && r.URL.Path == "/ig99/media_publish":
			seenIGPub = true
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "ig_media_1"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.Config{TokenEncryptionKey: strings.Repeat("ab", 32)}
	store := &fakeSocialStore{}
	svc := NewService(cfg, store, nil, nil, nil).WithEndpointsForTest(Endpoints{
		LinkedInBase:  srv.URL,
		MetaGraphBase: srv.URL,
		XBase:         srv.URL,
	})

	encTok, err := svc.EncryptToken("secret-platform-token")
	if err != nil {
		t.Fatalf("EncryptToken failed: %v", err)
	}
	store.channels = []db.SocialChannelRecord{
		{ID: 1, SiteID: 1, Platform: "linkedin", PublishMode: "official_api", TargetIdentifier: "urn:li:organization:111", ConfigEncrypted: encTok, HasAPIToken: true, IsEnabled: true},
		{ID: 2, SiteID: 1, Platform: "x", PublishMode: "official_api", ConfigEncrypted: encTok, HasAPIToken: true, IsEnabled: true},
		{ID: 3, SiteID: 1, Platform: "facebook", PublishMode: "official_api", TargetIdentifier: "page42", ConfigEncrypted: encTok, HasAPIToken: true, IsEnabled: true},
		{ID: 4, SiteID: 1, Platform: "instagram", PublishMode: "official_api", TargetIdentifier: "ig99", ConfigEncrypted: encTok, HasAPIToken: true, IsEnabled: true},
		{ID: 5, SiteID: 1, Platform: "clutch", PublishMode: "manual_copy", ProfileURL: "https://clutch.co/profile/macwell-technologies", IsEnabled: true},
	}

	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}
	variants, _, err := svc.AdaptVariants(context.Background(), site, "Custom ERP for Gujarat Businesses", "Macwell Technologies builds scalable School ERPs and WhatsApp CRMs in Amreli, Gujarat.", "https://macwelltechnologies.com/services/crm-development", []string{"linkedin", "x", "facebook", "instagram", "clutch"})
	if err != nil || len([]rune(variants["x"])) > 280 {
		t.Fatalf("unexpected adapted variants: %+v err=%v", variants, err)
	}
	varBytes, _ := json.Marshal(variants)
	store.posts = []db.SocialPostRecord{
		{
			ID:                   7,
			SiteID:               1,
			Title:                "Custom ERP for Gujarat Businesses",
			BaseContent:          "Macwell Technologies builds scalable School ERPs and WhatsApp CRMs in Amreli, Gujarat.",
			LinkURL:              "https://macwelltechnologies.com/services/crm-development",
			ImageURL:             "https://macwelltechnologies.com/og/og-share-1200x630-light.png",
			TargetPlatformsJSON:  `["linkedin","x","facebook","instagram","clutch"]`,
			PlatformVariantsJSON: string(varBytes),
			Status:               "draft",
		},
	}

	updated, results, err := svc.PublishPost(context.Background(), site, store.posts[0], nil)
	if err != nil {
		t.Fatalf("PublishPost failed: %v", err)
	}
	if !seenLinkedIn || !seenX || !seenFacebook || !seenIGPub {
		t.Fatalf("expected all 4 official API calls to fire: li=%t x=%t fb=%t ig=%t", seenLinkedIn, seenX, seenFacebook, seenIGPub)
	}
	if results["clutch"].Status != "ready_to_post" || results["clutch"].Mode != "manual_copy" {
		t.Fatalf("expected Clutch to remain honest manual_copy/ready_to_post, got %+v", results["clutch"])
	}
	if updated.Status != "partially_published" {
		t.Fatalf("expected partially_published while Clutch awaits manual copy, got %q", updated.Status)
	}
}
