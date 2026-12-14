//go:build !windows || !amd64 || !cgo

package tts

type Supertonic struct{}

func NewSupertonic(Config) (*Supertonic, error) {
	return nil, ErrUnsupportedPlatform
}

func (*Supertonic) Synthesize(string, int) (Audio, error) {
	return Audio{}, ErrUnsupportedPlatform
}

func (*Supertonic) Close() {}
