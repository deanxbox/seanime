package debrid_client

import (
	"regexp"
	"seanime/internal/database/models"
	"seanime/internal/events"
	"strings"
	"time"
)

var btih = regexp.MustCompile(`^([a-f0-9]{40}|[a-z2-7]{32})$`)

func (r *Repository) recordBlockedTorrent(hash string) {
	hash = strings.ToLower(hash)
	if !btih.MatchString(hash) {
		return
	}
	now := time.Now()
	db := r.db.Gorm()
	if err := db.Where("expires_at <= ?", now).Delete(&models.DebridBlockedTorrent{}).Error; err != nil {
		r.logger.Warn().Err(err).Msg("debrid: Could not prune expired blocks")
	}
	if err := db.Save(&models.DebridBlockedTorrent{Provider: "realdebrid", Hash: hash, ExpiresAt: now.Add(30 * 24 * time.Hour)}).Error; err != nil {
		r.logger.Warn().Err(err).Msg("debrid: Could not remember blocked torrent")
	} else if r.wsEventManager != nil {
		r.wsEventManager.SendEvent(events.InvalidateQueries, []string{events.SearchTorrentEndpoint})
	}
}

func (r *Repository) BlockedTorrents(provider string, hashes []string) map[string]bool {
	if provider != "realdebrid" || len(hashes) == 0 {
		return nil
	}
	keys := make([]string, len(hashes))
	for i, hash := range hashes {
		keys[i] = strings.ToLower(hash)
	}
	var blocked []string
	if err := r.db.Gorm().Model(&models.DebridBlockedTorrent{}).Where("provider = ? AND expires_at > ? AND hash IN ?", provider, time.Now(), keys).Pluck("hash", &blocked).Error; err != nil {
		r.logger.Warn().Err(err).Msg("debrid: Could not read blocked torrents")
		return nil
	}
	result := make(map[string]bool, len(blocked))
	for _, hash := range blocked {
		result[hash] = true
	}
	return result
}
