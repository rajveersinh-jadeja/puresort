package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// LookupMusicBrainz queries MusicBrainz's free recording search API for missing song metadata.
func LookupMusicBrainz(ctx context.Context, title, artist string) (SongHintOutput, bool) {
	qParts := []string{}
	if strings.TrimSpace(title) != "" {
		qParts = append(qParts, fmt.Sprintf(`recording:"%s"`, strings.TrimSpace(title)))
	}
	if strings.TrimSpace(artist) != "" {
		qParts = append(qParts, fmt.Sprintf(`artist:"%s"`, strings.TrimSpace(artist)))
	}
	if len(qParts) == 0 {
		return SongHintOutput{}, false
	}

	endpoint := "https://musicbrainz.org/ws/2/recording/?fmt=json&limit=1&query=" + url.QueryEscape(strings.Join(qParts, " AND "))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return SongHintOutput{}, false
	}
	req.Header.Set("User-Agent", "PureSort/0.1 (https://github.com/rajveersinh-jadeja/puresort)")

	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode >= 400 {
		if resp != nil {
			resp.Body.Close()
		}
		return SongHintOutput{}, false
	}
	defer resp.Body.Close()

	var parsed struct {
		Recordings []struct {
			Title        string `json:"title"`
			FirstRelease string `json:"first-release-date"`
			ArtistCredit []struct {
				Name string `json:"name"`
			} `json:"artist-credit"`
		} `json:"recordings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Recordings) == 0 {
		return SongHintOutput{}, false
	}

	rec := parsed.Recordings[0]
	var year int
	if len(rec.FirstRelease) >= 4 {
		if y, err := strconv.Atoi(rec.FirstRelease[:4]); err == nil && y >= 1900 && y <= 2035 {
			year = y
		}
	}
	foundArtist := ""
	if len(rec.ArtistCredit) > 0 {
		foundArtist = rec.ArtistCredit[0].Name
	}
	if year == 0 && foundArtist == "" {
		return SongHintOutput{}, false
	}
	return SongHintOutput{
		ReleaseYear: year,
		Artist:      foundArtist,
		Version:     "Original",
	}, true
}
