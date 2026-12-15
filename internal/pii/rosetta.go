package pii

import (
	"github.com/root462/NovaDesk/internal/rosetta"
	"github.com/root462/NovaDesk/internal/winarm"
)

// translated says novadesk runs under Rosetta: an Intel build on Apple
// silicon. Tests replace it.
var translated = rosetta.Translated

// emulated says novadesk runs under Windows on Arm's x64 emulation: an x64
// build on an Arm64 computer. Tests replace it.
var emulated = winarm.Emulated
