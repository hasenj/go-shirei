// Package cursorshape implements the staging wp-cursor-shape-v1 protocol
// (not shipped by upstream neurlang; originally hand-written inside shirei's
// wayland backend and graduated here). It lets the compositor draw the real
// themed cursor — the same cursor the rest of the desktop uses, correctly
// sized on HiDPI — with the client only naming a shape.
//
// Protocol:
//
//	wp_cursor_shape_manager_v1.get_pointer(new_id device, wl_pointer) -> opcode 1
//	wp_cursor_shape_device_v1.set_shape(serial, shape)                -> opcode 1
//
// Neither interface has events, so the proxies' Dispatch is a no-op.
package cursorshape

import (
	"errors"

	"go.hasen.dev/shirei/internal/wayland/wl"
)

// wp_cursor_shape_device_v1.shape enum values.
const (
	ShapeDefault      uint32 = 1
	ShapeContextMenu  uint32 = 2
	ShapeHelp         uint32 = 3
	ShapePointer      uint32 = 4
	ShapeProgress     uint32 = 5
	ShapeWait         uint32 = 6
	ShapeCell         uint32 = 7
	ShapeCrosshair    uint32 = 8
	ShapeText         uint32 = 9
	ShapeVerticalText uint32 = 10
	ShapeAlias        uint32 = 11
	ShapeCopy         uint32 = 12
	ShapeMove         uint32 = 13
	ShapeNoDrop       uint32 = 14
	ShapeNotAllowed   uint32 = 15
	ShapeGrab         uint32 = 16
	ShapeGrabbing     uint32 = 17
	ShapeEResize      uint32 = 18
	ShapeNResize      uint32 = 19
	ShapeNEResize     uint32 = 20
	ShapeNWResize     uint32 = 21
	ShapeSResize      uint32 = 22
	ShapeSEResize     uint32 = 23
	ShapeSWResize     uint32 = 24
	ShapeWResize      uint32 = 25
	ShapeEWResize     uint32 = 26
	ShapeNSResize     uint32 = 27
	ShapeNESWResize   uint32 = 28
	ShapeNWSEResize   uint32 = 29
	ShapeColResize    uint32 = 30
	ShapeRowResize    uint32 = 31
)

// Interface is the global's advertised interface name in the registry.
const Interface = "wp_cursor_shape_manager_v1"

type Manager struct{ wl.BaseProxy }

func (*Manager) Dispatch(*wl.Event) {}

type Device struct{ wl.BaseProxy }

func (*Device) Dispatch(*wl.Event) {}

var errNoContext = errors.New("cursorshape: proxy has no context")

// BindManager binds wp_cursor_shape_manager_v1 from the registry.
func BindManager(registry *wl.Registry, name, version uint32) (*Manager, error) {
	ctx := registry.Context()
	if ctx == nil {
		return nil, errNoContext
	}
	mgr := &Manager{}
	ctx.Register(mgr)
	if err := registry.Bind(name, Interface, version, mgr); err != nil {
		return nil, err
	}
	return mgr, nil
}

// GetPointer creates the per-pointer shape device.
func (m *Manager) GetPointer(pointer *wl.Pointer) (*Device, error) {
	ctx := m.Context()
	if ctx == nil {
		return nil, errNoContext
	}
	dev := &Device{}
	ctx.Register(dev)
	if err := ctx.SendRequest(m, 1, dev, pointer); err != nil {
		return nil, err
	}
	return dev, nil
}

// SetShape asks the compositor to draw the named shape for this enter serial.
func (d *Device) SetShape(serial, shape uint32) error {
	ctx := d.Context()
	if ctx == nil {
		return errNoContext
	}
	return ctx.SendRequest(d, 1, serial, shape)
}
