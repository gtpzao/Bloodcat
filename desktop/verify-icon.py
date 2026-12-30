import ctypes, struct, sys
from pathlib import Path
from ctypes import wintypes
root=Path(sys.argv[1])
ico=(root/'Bloodcat.ico').read_bytes()
count=struct.unpack_from("<H",ico,4)[0]
assert count==7
k=ctypes.WinDLL("kernel32",use_last_error=True)
u=ctypes.WinDLL("user32",use_last_error=True)
k.LoadLibraryExW.argtypes=[wintypes.LPCWSTR,wintypes.HANDLE,wintypes.DWORD]
k.LoadLibraryExW.restype=wintypes.HMODULE
k.FindResourceW.argtypes=[wintypes.HMODULE,ctypes.c_void_p,ctypes.c_void_p]
k.FindResourceW.restype=wintypes.HRSRC
k.SizeofResource.argtypes=[wintypes.HMODULE,wintypes.HRSRC]
k.SizeofResource.restype=wintypes.DWORD
k.LoadResource.argtypes=[wintypes.HMODULE,wintypes.HRSRC]
k.LoadResource.restype=wintypes.HANDLE
k.LockResource.argtypes=[wintypes.HANDLE]
k.LockResource.restype=ctypes.c_void_p
k.FreeLibrary.argtypes=[wintypes.HMODULE]
u.LoadImageW.argtypes=[wintypes.HINSTANCE,ctypes.c_void_p,wintypes.UINT,ctypes.c_int,ctypes.c_int,wintypes.UINT]
u.LoadImageW.restype=wintypes.HANDLE
u.DestroyIcon.argtypes=[wintypes.HANDLE]
for name in ("bloodcat.exe","Bloodcat-GUI.exe"):
  mod=k.LoadLibraryExW(str(root/name),None,2)
  assert mod, name
  def read(resid,kind):
    r=k.FindResourceW(mod,resid,kind)
    assert r,(name,resid,kind)
    return ctypes.string_at(k.LockResource(k.LoadResource(mod,r)),k.SizeofResource(mod,r))
  try:
    group=read(101,14); assert struct.unpack_from("<H",group,4)[0]==count
    for i in range(count):
      _,_,_,_,_,_,size,offset=struct.unpack_from("<BBBBHHII",ico,6+i*16)
      rid=struct.unpack_from("<H",group,6+i*14+12)[0]
      assert read(rid,3)==ico[offset:offset+size],(name,i)
    h=u.LoadImageW(mod,101,1,32,32,0)
    assert h,(name,"LoadImage failed")
    u.DestroyIcon(h)
    print("PASS",name,"7 exact approved icon frames, Win32 load succeeds")
  finally:k.FreeLibrary(mod)