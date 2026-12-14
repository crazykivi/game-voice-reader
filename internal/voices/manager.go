package voices

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

const (
	VoiceCount      = 10
	DefaultJasonID  = 5
	DefaultLuciaID  = 3
	settingsVersion = 1
)

type Config struct {
	Version           int            `json:"version"`
	ProtagonistVoices map[string]int `json:"protagonist_voices"`
	CharacterVoices   map[string]int `json:"character_voices"`
	NPCVoicePool      []int          `json:"npc_voice_pool"`
}

type Manager struct {
	mu     sync.RWMutex
	path   string
	config Config
}

func DefaultConfig() Config {
	return Config{
		Version: settingsVersion,
		ProtagonistVoices: map[string]int{
			"jason": DefaultJasonID,
			"lucia": DefaultLuciaID,
		},
		CharacterVoices: make(map[string]int),
		NPCVoicePool:    []int{0, 1, 2, 4, 6, 7, 8, 9},
	}
}

func Load(path string) (*Manager, error) {
	manager := &Manager{path: path, config: DefaultConfig()}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := manager.saveLocked(); err != nil {
			return nil, err
		}
		return manager, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read voice settings: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("decode voice settings: %w", err)
	}
	if config.Version != settingsVersion {
		return nil, fmt.Errorf("unsupported voice settings version %d", config.Version)
	}
	if config.ProtagonistVoices == nil {
		config.ProtagonistVoices = manager.config.ProtagonistVoices
	}
	if config.CharacterVoices == nil {
		config.CharacterVoices = make(map[string]int)
	}
	if config.NPCVoicePool == nil {
		config.NPCVoicePool = manager.config.NPCVoicePool
	}
	manager.config = config
	if err := validateConfig(manager.config); err != nil {
		return nil, err
	}
	return manager, nil
}

func (m *Manager) VoiceForCharacter(name string) (int, error) {
	key := normalizeName(name)
	if key == "" {
		return 0, errors.New("character name is empty")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if voice, ok := m.config.ProtagonistVoices[key]; ok {
		return voice, nil
	}
	if voice, ok := m.config.CharacterVoices[key]; ok {
		return voice, nil
	}

	voice := stableVoice(key, m.config.NPCVoicePool)
	m.config.CharacterVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		delete(m.config.CharacterVoices, key)
		return 0, err
	}
	return voice, nil
}

func (m *Manager) SetProtagonistVoice(name string, voice int) error {
	key := normalizeName(name)
	if key != "jason" && key != "lucia" {
		return fmt.Errorf("%q is not a supported protagonist", name)
	}
	if !validVoice(voice) {
		return fmt.Errorf("voice ID must be between 0 and %d", VoiceCount-1)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	previous := m.config.ProtagonistVoices[key]
	m.config.ProtagonistVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		m.config.ProtagonistVoices[key] = previous
		return err
	}
	return nil
}

func (m *Manager) SetCharacterVoice(name string, voice int) error {
	key := normalizeName(name)
	if key == "" {
		return errors.New("character name is empty")
	}
	if key == "jason" || key == "lucia" {
		return errors.New("use SetProtagonistVoice for Jason or Lucia")
	}
	if !validVoice(voice) {
		return fmt.Errorf("voice ID must be between 0 and %d", VoiceCount-1)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	previous, existed := m.config.CharacterVoices[key]
	m.config.CharacterVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		if existed {
			m.config.CharacterVoices[key] = previous
		} else {
			delete(m.config.CharacterVoices, key)
		}
		return err
	}
	return nil
}

func (m *Manager) Snapshot() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config := Config{
		Version:           m.config.Version,
		ProtagonistVoices: cloneMap(m.config.ProtagonistVoices),
		CharacterVoices:   cloneMap(m.config.CharacterVoices),
		NPCVoicePool:      append([]int(nil), m.config.NPCVoicePool...),
	}
	return config
}

func (m *Manager) saveLocked() error {
	if err := validateConfig(m.config); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return fmt.Errorf("create voice settings directory: %w", err)
	}

	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode voice settings: %w", err)
	}
	temp := m.path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write temporary voice settings: %w", err)
	}
	if err := os.Rename(temp, m.path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("replace voice settings: %w", err)
	}
	return nil
}

func validateConfig(config Config) error {
	if config.Version != settingsVersion {
		return fmt.Errorf("unsupported voice settings version %d", config.Version)
	}
	for _, name := range []string{"jason", "lucia"} {
		voice, ok := config.ProtagonistVoices[name]
		if !ok || !validVoice(voice) {
			return fmt.Errorf("invalid voice configured for %s", name)
		}
	}
	for name, voice := range config.CharacterVoices {
		if normalizeName(name) == "" || !validVoice(voice) {
			return fmt.Errorf("invalid voice assignment for character %q", name)
		}
	}
	if len(config.NPCVoicePool) == 0 {
		return errors.New("NPC voice pool must not be empty")
	}
	seen := make(map[int]struct{}, len(config.NPCVoicePool))
	for _, voice := range config.NPCVoicePool {
		if !validVoice(voice) {
			return fmt.Errorf("invalid NPC voice ID %d", voice)
		}
		if _, ok := seen[voice]; ok {
			return fmt.Errorf("duplicate NPC voice ID %d", voice)
		}
		seen[voice] = struct{}{}
	}
	return nil
}

func stableVoice(name string, pool []int) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(name))
	return pool[int(hash.Sum32())%len(pool)]
}

func normalizeName(value string) string {
	var builder strings.Builder
	space := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			space = false
			continue
		}
		if builder.Len() > 0 && !space {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func validVoice(voice int) bool {
	return voice >= 0 && voice < VoiceCount
}

func cloneMap(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}func Load(path string) (*Manager, error) {
	manager := &Manager{path: path, config: DefaultConfig()}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := manager.saveLocked(); err != nil {
			return nil, err
		}
		return manager, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read voice settings: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("decode voice settings: %w", err)
	}
	if config.Version != settingsVersion {
		return nil, fmt.Errorf("unsupported voice settings version %d", config.Version)
	}
	if config.ProtagonistVoices == nil {
		config.ProtagonistVoices = manager.config.ProtagonistVoices
	}
	if config.CharacterVoices == nil {
		config.CharacterVoices = make(map[string]int)
	}
	if config.NPCVoicePool == nil {
		config.NPCVoicePool = manager.config.NPCVoicePool
	}
	manager.config = config
	if err := validateConfig(manager.config); err != nil {
		return nil, err
	}
	return manager, nil
}

func (m *Manager) VoiceForCharacter(name string) (int, error) {
	key := normalizeName(name)
	if key == "" {
		return 0, errors.New("character name is empty")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if voice, ok := m.config.ProtagonistVoices[key]; ok {
		return voice, nil
	}
	if voice, ok := m.config.CharacterVoices[key]; ok {
		return voice, nil
	}

	voice := stableVoice(key, m.config.NPCVoicePool)
	m.config.CharacterVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		delete(m.config.CharacterVoices, key)
		return 0, err
	}
	return voice, nil
}

func (m *Manager) SetProtagonistVoice(name string, voice int) error {
	key := normalizeName(name)
	if key != "jason" && key != "lucia" {
		return fmt.Errorf("%q is not a supported protagonist", name)
	}
	if !validVoice(voice) {
		return fmt.Errorf("voice ID must be between 0 and %d", VoiceCount-1)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	previous := m.config.ProtagonistVoices[key]
	m.config.ProtagonistVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		m.config.ProtagonistVoices[key] = previous
		return err
	}
	return nil
}

func (m *Manager) SetCharacterVoice(name string, voice int) error {
	key := normalizeName(name)
	if key == "" {
		return errors.New("character name is empty")
	}
	if key == "jason" || key == "lucia" {
		return errors.New("use SetProtagonistVoice for Jason or Lucia")
	}
	if !validVoice(voice) {
		return fmt.Errorf("voice ID must be between 0 and %d", VoiceCount-1)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	previous, existed := m.config.CharacterVoices[key]
	m.config.CharacterVoices[key] = voice
	if err := m.saveLocked(); err != nil {
		if existed {
			m.config.CharacterVoices[key] = previous
		} else {
			delete(m.config.CharacterVoices, key)
		}
		return err
	}
	return nil
}

func (m *Manager) Snapshot() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config := Config{
		Version:           m.config.Version,
		ProtagonistVoices: cloneMap(m.config.ProtagonistVoices),
		CharacterVoices:   cloneMap(m.config.CharacterVoices),
		NPCVoicePool:      append([]int(nil), m.config.NPCVoicePool...),
	}
	return config
}

func (m *Manager) saveLocked() error {
	if err := validateConfig(m.config); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return fmt.Errorf("create voice settings directory: %w", err)
	}

	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode voice settings: %w", err)
	}
	temp := m.path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write temporary voice settings: %w", err)
	}
	if err := os.Rename(temp, m.path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("replace voice settings: %w", err)
	}
	return nil
}

func validateConfig(config Config) error {
	if config.Version != settingsVersion {
		return fmt.Errorf("unsupported voice settings version %d", config.Version)
	}
	for _, name := range []string{"jason", "lucia"} {
		voice, ok := config.ProtagonistVoices[name]
		if !ok || !validVoice(voice) {
			return fmt.Errorf("invalid voice configured for %s", name)
		}
	}
	for name, voice := range config.CharacterVoices {
		if normalizeName(name) == "" || !validVoice(voice) {
			return fmt.Errorf("invalid voice assignment for character %q", name)
		}
	}
	if len(config.NPCVoicePool) == 0 {
		return errors.New("NPC voice pool must not be empty")
	}
	seen := make(map[int]struct{}, len(config.NPCVoicePool))
	for _, voice := range config.NPCVoicePool {
		if !validVoice(voice) {
			return fmt.Errorf("invalid NPC voice ID %d", voice)
		}
		if _, ok := seen[voice]; ok {
			return fmt.Errorf("duplicate NPC voice ID %d", voice)
		}
		seen[voice] = struct{}{}
	}
	return nil
}

func stableVoice(name string, pool []int) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(name))
	return pool[int(hash.Sum32())%len(pool)]
}

func normalizeName(value string) string {
	var builder strings.Builder
	space := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			space = false
			continue
		}
		if builder.Len() > 0 && !space {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func validVoice(voice int) bool {
	return voice >= 0 && voice < VoiceCount
}

func cloneMap(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
