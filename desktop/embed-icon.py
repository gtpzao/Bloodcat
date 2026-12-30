#!/usr/bin/env python3
"""Embed the canonical multi-resolution ICO as a Windows PE icon resource."""
import ctypes
from ctypes import wintypes
import struct
from pathlib import Path
import sys
exe, icon = map(Path, sys.argv[1:3])
raw = icon.read_bytes()
reserved, typ, count = struct.unpack_from("<HHH", raw)
if reserved != 0 or typ != 1 or not count:
    raise SystemExit("Invalid ICO")
k = ctypes.WinDLL("kernel32", use_last_error=True)
k.BeginUpdateResourceW.argtypes = [wintypes.LPCWSTR, wintypes.BOOL]
k.BeginUpdateResourceW.restype = wintypes.HANDLE
k.UpdateResourceW.argtypes = [wintypes.HANDLE, ctypes.c_void_p, ctypes.c_void_p, wintypes.WORD, ctypes.c_void_p, wintypes.DWORD]
k.UpdateResourceW.restype = wintypes.BOOL
k.EndUpdateResourceW.argtypes = [wintypes.HANDLE, wintypes.BOOL]
k.EndUpdateResourceW.restype = wintypes.BOOL
handle = k.BeginUpdateResourceW(str(exe.resolve()), False)
if not handle:
    raise ctypes.WinError(ctypes.get_last_error())
def add(kind, name, payload):
    buf = ctypes.create_string_buffer(payload)
    if not k.UpdateResourceW(handle, kind, name, 0, buf, len(payload)):
        raise ctypes.WinError(ctypes.get_last_error())
try:
    group = bytearray(struct.pack("<HHH", 0, 1, count))
    for i in range(count):
        w,h,colors,rsv,planes,bpp,size,offset = struct.unpack_from("<BBBBHHII",raw,6+16*i)
        if offset+size > len(raw):
            raise ValueError("Truncated ICO")
        num = 201+i
        add(3,num,raw[offset:offset+size])
        group += struct.pack("<BBBBHHIH",w,h,colors,rsv,planes,bpp,size,num)
    add(14,101,bytes(group))
except BaseException:
    k.EndUpdateResourceW(handle, True)
    raise
if not k.EndUpdateResourceW(handle, False):
    raise ctypes.WinError(ctypes.get_last_error())
print(f"Embedded {count} Bloodcat icon sizes into {exe.name}")