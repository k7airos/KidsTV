package web

import "embed"

// StaticFS contains the 100% LAN-offline, ES2019/Chromium-83 compatible TV and Companion frontends.
//
//go:embed static/*
var StaticFS embed.FS
