package app

// Each engine registers itself with core.
import (
	_ "github.com/ethanpil/teeter-totter/internal/engines/kitten"
	_ "github.com/ethanpil/teeter-totter/internal/engines/kokoro"
	_ "github.com/ethanpil/teeter-totter/internal/engines/piper"
)
