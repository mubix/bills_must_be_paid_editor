$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('bills-smoke-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $root | Out-Null
$process = $null
try {
  $exe = Join-Path $root 'bills-editor.exe'
  go build -trimpath -buildvcs=false -o $exe ./cmd/bills-editor
  if ($LASTEXITCODE -ne 0) { throw 'Native Windows build failed' }
  & $exe --version
  $log = Join-Path $root 'stdout.txt'
  $process = Start-Process -FilePath $exe -ArgumentList '--demo','--no-browser' -PassThru -RedirectStandardOutput $log -RedirectStandardError (Join-Path $root 'stderr.txt')
  $text = ''
  for ($i=0; $i -lt 100; $i++) { Start-Sleep -Milliseconds 100; $text = Get-Content -Raw $log; if ($text -match 'Launch shortcut: ([^\r\n]+)') { break } }
  if ($text -notmatch 'Launch shortcut: ([^\r\n]+)') { throw 'Editor did not start' }
  $shortcut = Get-Content -Raw -LiteralPath $Matches[1]
  if ($shortcut -notmatch 'url=([^"<>]+)') { throw 'Missing launch URL' }
  $uri = [Uri]$Matches[1]
  $origin = $uri.GetLeftPart([UriPartial]::Authority)
  $token = $uri.Fragment.Substring('#launch='.Length)
  $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
  function Call-Editor($action, $body) { Invoke-RestMethod -Method Post -Uri ($origin + '/api/' + $action) -WebSession $session -Headers @{Origin=$origin} -ContentType 'application/json' -Body ($body | ConvertTo-Json -Depth 10 -Compress) }
  $null = Call-Editor 'session' @{token=$token}
  $info = Call-Editor 'info' @{}
  # Invoke-RestMethod emits a JSON array as one pipeline object; enumerate its entries.
  $found = @(Call-Editor 'discover' @{} | Write-Output)
  if ($found.Count -ne 2) { throw "Discovery failed: expected 2 saves, received $($found.Count)" }
  $save = Call-Editor 'load' @{id=$found[0].id}
  $originalPath = Join-Path $info.folder $save.candidate.relative
  $originalBytes = [IO.File]::ReadAllBytes($originalPath)
  $request = @{id=$save.candidate.id;revision=$save.revision;edits=@{'/moneyBig'='"4321"';'/cards/street_smart_king_piggy_damage'='1';'/skills/limit_break_damage_1'='1';'/coins/first_blood'='1';'/prestige-items/loot_bracelet'='2';'/gadgets/1'='1';'/pigs/el_gringo'='4';'/hammers/7'='2'};confirmed=$true}
  $null = Call-Editor 'review' $request
  $written = Call-Editor 'save' $request
  $current = Call-Editor 'load' @{id=$save.candidate.id}
  if (($current.fields | Where-Object id -eq '/moneyBig').value -ne '"4321"') { throw 'Native save failed' }
  foreach ($id in @('/cards/street_smart_king_piggy_damage','/skills/limit_break_damage_1','/coins/first_blood','/gadgets/1')) { if (($current.fields | Where-Object id -eq $id).value -ne '1') { throw ('Native collection save failed: ' + $id) } }
  if (($current.fields | Where-Object id -eq '/prestige-items/loot_bracelet').value -ne '2') { throw 'Native accessory save failed' }
  if (($current.fields | Where-Object id -eq '/pigs/el_gringo').value -ne '4') { throw 'Native pig save failed' }
  if (($current.fields | Where-Object id -eq '/hammers/7').value -ne '2') { throw 'Native hammer save failed' }
  $restore = @{id=$current.candidate.id;revision=$current.revision;backup=$written.backup;confirmed=$true}
  $null = Call-Editor 'restore-preview' $restore
  $null = Call-Editor 'restore' $restore
  $restoredBytes = [IO.File]::ReadAllBytes((Join-Path $info.folder $current.candidate.relative))
  if ([Convert]::ToBase64String($originalBytes) -ne [Convert]::ToBase64String($restoredBytes)) { throw 'Restore was not byte-exact' }
  $null = Call-Editor 'quit' @{}
  if (-not $process.WaitForExit(10000)) { throw 'Quit did not stop the process' }
  Write-Output "PASS: launch, discovery ($($found.Count) saves), review, save, exact restore, and clean shutdown on $([Runtime.InteropServices.RuntimeInformation]::OSDescription)."
} finally {
  if ($process -and -not $process.HasExited) { Stop-Process -Id $process.Id -Force }
  Remove-Item -LiteralPath $root -Recurse -Force
}
