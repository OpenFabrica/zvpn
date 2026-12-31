$ErrorActionPreference = 'Stop'

$installer = Get-ChildItem artifact -Recurse -Filter '*setup*.exe' | Select-Object -First 1
$tunnelTest = Get-ChildItem artifact -Recurse -Filter 'tunnel.test.exe' | Select-Object -First 1
$installDirectory = Join-Path $env:LOCALAPPDATA 'Programs\ZVPN'

Start-Process $installer.FullName -ArgumentList '/S' -Wait
Get-ChildItem $installDirectory | Format-Table Name, Length
foreach ($file in 'ZVPN.exe', 'zvpn-net.exe', 'wintun.dll', 'ThirdPartyNotices.txt') {
    if (-not (Test-Path (Join-Path $installDirectory $file))) { throw "missing $file" }
}
$driver = Get-AuthenticodeSignature (Join-Path $installDirectory 'wintun.dll')
if ($driver.Status -ne 'Valid') { throw "wintun.dll signature: $($driver.Status)" }

Copy-Item $tunnelTest.FullName $installDirectory
$env:ZVPN_TEST_SYSTEM_TUNNEL = '1'
& (Join-Path $installDirectory 'tunnel.test.exe') '-test.v' '-test.run=^(TestSystemTunnel|TestSystemTunnelAfterCrash|TestSystemTunnelCanceledDuringSetup)$' '-test.timeout=4m'
if ($LASTEXITCODE -ne 0) { throw 'system tunnel test failed' }
Remove-Item (Join-Path $installDirectory 'tunnel.test.exe')

[Text.Encoding]::RegisterProvider([Text.CodePagesEncodingProvider]::Instance)
$profileDirectory = Join-Path $env:APPDATA 'UniVPN\config'
New-Item -ItemType Directory -Force $profileDirectory | Out-Null
$profileText = "[GLOBAL]`r`niConnectionType = 1`r`nDescription = 演示网关`r`nGatewayAddress = vpn.example.org`r`nGatewayPort = 443`r`nTunnelMode = 2`r`n"
[IO.File]::WriteAllBytes((Join-Path $profileDirectory '研发网.ini'), [Text.Encoding]::GetEncoding('gb18030').GetBytes($profileText))

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
New-Item -ItemType Directory -Force screenshots | Out-Null
$application = Start-Process (Join-Path $installDirectory 'ZVPN.exe') -PassThru
Start-Sleep -Seconds 8
$application.Refresh()
if ($application.HasExited) { throw "ZVPN exited with $($application.ExitCode)" }
if ($application.MainWindowTitle -ne 'ZVPN') { throw "unexpected window title '$($application.MainWindowTitle)'" }
$bounds = [Windows.Forms.Screen]::PrimaryScreen.Bounds
$bitmap = [Drawing.Bitmap]::new($bounds.Width, $bounds.Height)
[Drawing.Graphics]::FromImage($bitmap).CopyFromScreen($bounds.Location, [Drawing.Point]::Empty, $bounds.Size)
$bitmap.Save((Join-Path (Get-Location) 'screenshots\main.png'))
Stop-Process $application
