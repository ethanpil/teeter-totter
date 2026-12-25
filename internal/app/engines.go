package app

// Each engine registers itself with core.
import (
	_ "github.com/ethanpil/teeter-totter/internal/engines/chatterbox"
	_ "github.com/ethanpil/teeter-totter/internal/engines/kitten"
	_ "github.com/ethanpil/teeter-totter/internal/engines/kokoro"
	_ "github.com/ethanpil/teeter-totter/internal/engines/phonon"
	_ "github.com/ethanpil/teeter-totter/internal/engines/piper"
	_ "github.com/ethanpil/teeter-totter/internal/engines/pocket"
	_ "github.com/ethanpil/teeter-totter/internal/engines/qwen"
	_ "github.com/ethanpil/teeter-totter/internal/engines/supertonic"
)
