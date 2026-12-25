//go:build android && cgo

package darkmode

/*
#cgo LDFLAGS: -landroid
#include <android/configuration.h>

static int shirei_ext_darkmode_android_is_night(void *cfg) {
	if (!cfg) {
		return 0;
	}
	return (AConfiguration_getUiModeNight((AConfiguration *)cfg) == ACONFIGURATION_UI_MODE_NIGHT_YES) ? 1 : 0;
}
*/
import "C"

import (
	"unsafe"

	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/androidbackend"
)

func readAndroidConfig() unsafe.Pointer {
	if cfg := androidbackend.Configuration(); cfg != nil {
		return cfg
	}
	if ctx, ok := shirei.GetHost().EscapeHatchBackendContext.(interface{ Configuration() unsafe.Pointer }); ok {
		return ctx.Configuration()
	}
	return nil
}

func refreshAndroidDarkMode() {
	setDarkMode(C.shirei_ext_darkmode_android_is_night(readAndroidConfig()) == 1)
}

func initPlatform() {
	refreshAndroidDarkMode()
	androidbackend.OnConfigChanged(refreshAndroidDarkMode)
}
