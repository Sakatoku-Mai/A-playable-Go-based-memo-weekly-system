$PngPath = "D:\GoLang_Project\ZhouBao\assets\icon.png"
$IcoPath = "D:\GoLang_Project\ZhouBao\assets\icon.ico"

$pngBytes = [System.IO.File]::ReadAllBytes($PngPath)

$header = New-Object byte[] 6
$header[2] = 1
$header[4] = 1

$entry = New-Object byte[] 16
$entry[0] = 0
$entry[1] = 0
$entry[2] = 0
$entry[3] = 0
$entry[4] = 1
$entry[5] = 0
$entry[6] = 32
$entry[7] = 0
$size = $pngBytes.Length
$entry[8]  = $size -band 0xFF
$entry[9]  = ($size -shr 8) -band 0xFF
$entry[10] = ($size -shr 16) -band 0xFF
$entry[11] = ($size -shr 24) -band 0xFF
$entry[12] = 22
$entry[13] = 0
$entry[14] = 0
$entry[15] = 0

$ms = New-Object System.IO.MemoryStream
$ms.Write($header, 0, 6)
$ms.Write($entry, 0, 16)
$ms.Write($pngBytes, 0, $pngBytes.Length)

[System.IO.File]::WriteAllBytes($IcoPath, $ms.ToArray())
$ms.Dispose()

Write-Host "ICO generated: $IcoPath"
