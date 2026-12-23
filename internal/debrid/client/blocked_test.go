package debrid_client

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"seanime/internal/database/db"
	"seanime/internal/database/models"
	"seanime/internal/debrid/debrid"
	"seanime/internal/debrid/realdebrid"
	hibiketorrent "seanime/internal/extension/hibike/torrent"
	"seanime/internal/util"

	"github.com/stretchr/testify/require"
)

func TestBlockedTorrentPersistence(t *testing.T) {
	t.Setenv("TEST_ENV", "false")
	dir := t.TempDir()
	open := func() *Repository {
		logger := util.NewLogger()
		database, err := db.NewDatabase(dir, "blocked", logger)
		require.NoError(t, err)
		sql, err := database.Gorm().DB()
		require.NoError(t, err)
		t.Cleanup(func() { sql.Close() })
		return &Repository{db: database, logger: logger}
	}
	r := open()
	hash := strings.Repeat("a", 40)
	r.recordBlockedTorrent(hash)
	r.recordBlockedTorrent(strings.ToUpper(hash))
	r.recordBlockedTorrent("invalid")
	r = open()
	hashes := []string{strings.ToUpper(hash), "invalid"}
	require.Equal(t, map[string]bool{hash: true}, r.BlockedTorrents("realdebrid", hashes))
	require.Empty(t, r.BlockedTorrents("torbox", hashes))
	require.NoError(t, r.db.Gorm().Model(&models.DebridBlockedTorrent{}).Where("hash = ?", hash).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	require.Empty(t, r.BlockedTorrents("realdebrid", hashes))
}

func TestBlockedReleaseFallback(t *testing.T) {
	torrents := []*hibiketorrent.AnimeTorrent{{InfoHash: "FIRST"}, {InfoHash: "first"}, {InfoHash: "blocked"}, {InfoHash: "uncached"}, {InfoHash: "CACHED"}}
	rejected := map[string]bool{}
	require.False(t, retryBlocked(errors.New("timeout"), torrents[0], rejected))
	err := fmt.Errorf("get info: %w", realdebrid.ErrFileBlocked)
	require.True(t, retryBlocked(err, torrents[0], rejected))
	require.False(t, retryBlocked(err, torrents[1], rejected))
	blocked := map[string]bool{"blocked": true}
	avail := map[string]debrid.TorrentItemInstantAvailability{"cached": {}}
	all := filterDebridCandidates(torrents, blocked, rejected, avail, false)
	require.Len(t, all, 2)
	require.Same(t, torrents[3], all[0].Torrent)
	cached := filterDebridCandidates(torrents, blocked, rejected, avail, true)
	require.Len(t, cached, 1)
	require.Same(t, torrents[4], cached[0].Torrent)
	require.Empty(t, filterDebridCandidates(torrents, nil, nil, nil, true))
}
