# Generate standard Windows icon frames and the favicon from the canonical PNG.
param([string]$Root=(Split-Path -Parent $PSScriptRoot))
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Drawing
$asset=Join-Path $Root 'assets'
$png=Join-Path $asset 'bloodcat.png'
$src=[Drawing.Image]::FromFile($png)
$frames=[Collections.Generic.List[object]]::new()
try {
 foreach($size in 16,24,32,48,64,128,256) {
  $bm=[Drawing.Bitmap]::new($size,$size,[Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g=[Drawing.Graphics]::FromImage($bm)
  try {
   $g.Clear([Drawing.Color]::Transparent)
   $g.CompositingMode=[Drawing.Drawing2D.CompositingMode]::SourceCopy
   $g.InterpolationMode=[Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
   $g.PixelOffsetMode=[Drawing.Drawing2D.PixelOffsetMode]::HighQuality
   $g.DrawImage($src,[Drawing.Rectangle]::new(0,0,$size,$size))
   $ms=[IO.MemoryStream]::new()
   try {$bm.Save($ms,[Drawing.Imaging.ImageFormat]::Png);$bytes=$ms.ToArray()}finally{$ms.Dispose()}
   $frames.Add([pscustomobject]@{size=$size;data=$bytes})
   if($size -eq 128){[IO.File]::WriteAllBytes((Join-Path $asset 'bloodcat-128.png'),$bytes)}
   if($size -eq 32){[IO.File]::WriteAllBytes((Join-Path $asset 'bloodcat-32.png'),$bytes)}
  }finally{$g.Dispose();$bm.Dispose()}
 }
 $stream=[IO.File]::Create((Join-Path $asset 'Bloodcat.ico'))
 $bw=[IO.BinaryWriter]::new($stream)
 try {
  $bw.Write([uint16]0);$bw.Write([uint16]1);$bw.Write([uint16]$frames.Count)
  $offset=6+16*$frames.Count
  foreach($frame in $frames){
   $dimension=if($frame.size -eq 256){[byte]0}else{[byte]$frame.size}
   $bw.Write($dimension);$bw.Write($dimension);$bw.Write([byte]0);$bw.Write([byte]0)
   $bw.Write([uint16]1);$bw.Write([uint16]32);$bw.Write([uint32]$frame.data.Length);$bw.Write([uint32]$offset)
   $offset+=$frame.data.Length
  }
  foreach($frame in $frames){$bw.Write([byte[]]$frame.data)}
 }finally{$bw.Dispose();$stream.Dispose()}
}finally{$src.Dispose()}
Write-Output 'Generated 7 icon resolutions and 32/128px PNG previews.'