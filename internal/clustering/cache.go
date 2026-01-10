package clustering

import (
	"sync"
	"time"

	"github.com/git-smart-commit/backend/internal/models"
)

// Cache provides caching for AI analysis results
type Cache struct {
	intents  map[string]cacheEntry[models.HunkIntent]
	groups   map[string]cacheEntry[[]models.ChangeGroup]
	mu       sync.RWMutex
	ttl      time.Duration
	maxSize  int
}

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// NewCache creates a new cache with the specified TTL and max size
func NewCache(ttl time.Duration, maxSize int) *Cache {
	c := &Cache{
		intents: make(map[string]cacheEntry[models.HunkIntent]),
		groups:  make(map[string]cacheEntry[[]models.ChangeGroup]),
		ttl:     ttl,
		maxSize: maxSize,
	}

	// Start cleanup goroutine
	go c.cleanup()

	return c
}

// GetIntent retrieves a cached intent by hunk ID
func (c *Cache) GetIntent(hunkID string) (models.HunkIntent, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.intents[hunkID]
	if !ok || time.Now().After(entry.expiresAt) {
		return models.HunkIntent{}, false
	}

	return entry.value, true
}

// SetIntent caches an intent for a hunk
func (c *Cache) SetIntent(hunkID string, intent models.HunkIntent) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Check size limit
	if len(c.intents) >= c.maxSize {
		c.evictOldest()
	}

	c.intents[hunkID] = cacheEntry[models.HunkIntent]{
		value:     intent,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// GetGroups retrieves cached groups by a cache key
func (c *Cache) GetGroups(key string) ([]models.ChangeGroup, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.groups[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}

	return entry.value, true
}

// SetGroups caches groups
func (c *Cache) SetGroups(key string, groups []models.ChangeGroup) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.groups) >= c.maxSize {
		c.evictOldestGroups()
	}

	c.groups[key] = cacheEntry[[]models.ChangeGroup]{
		value:     groups,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// Clear clears all cached data
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.intents = make(map[string]cacheEntry[models.HunkIntent])
	c.groups = make(map[string]cacheEntry[[]models.ChangeGroup])
}

// Stats returns cache statistics
func (c *Cache) Stats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return CacheStats{
		IntentCount: len(c.intents),
		GroupCount:  len(c.groups),
		MaxSize:     c.maxSize,
		TTL:         c.ttl,
	}
}

// CacheStats holds cache statistics
type CacheStats struct {
	IntentCount int           `json:"intent_count"`
	GroupCount  int           `json:"group_count"`
	MaxSize     int           `json:"max_size"`
	TTL         time.Duration `json:"ttl"`
}

func (c *Cache) evictOldest() {
	var oldestKey string
	var oldestTime time.Time

	for key, entry := range c.intents {
		if oldestKey == "" || entry.expiresAt.Before(oldestTime) {
			oldestKey = key
			oldestTime = entry.expiresAt
		}
	}

	if oldestKey != "" {
		delete(c.intents, oldestKey)
	}
}

func (c *Cache) evictOldestGroups() {
	var oldestKey string
	var oldestTime time.Time

	for key, entry := range c.groups {
		if oldestKey == "" || entry.expiresAt.Before(oldestTime) {
			oldestKey = key
			oldestTime = entry.expiresAt
		}
	}

	if oldestKey != "" {
		delete(c.groups, oldestKey)
	}
}

func (c *Cache) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		c.mu.Lock()
		now := time.Now()

		// Clean expired intents
		for key, entry := range c.intents {
			if now.After(entry.expiresAt) {
				delete(c.intents, key)
			}
		}

		// Clean expired groups
		for key, entry := range c.groups {
			if now.After(entry.expiresAt) {
				delete(c.groups, key)
			}
		}

		c.mu.Unlock()
	}
}
