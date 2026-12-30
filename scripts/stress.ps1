param([string]$Exe=".\minipilot.exe",[int]$Port=9420,[ValidateRange(1,10000)][int]$Rounds=200)
$ErrorActionPreference='Stop'
function Invoke-MiniStep {
 $out=& $Exe -port $Port -timeout 8s @args
 if($LASTEXITCODE -ne 0){throw "Failed at $i $args"}
 $out|ConvertFrom-Json
}
if((Invoke-MiniStep page).title -ne 'MiniPilot smoke test'){throw 'Only run against the isolated testdata/demo project'}
$initial=(Invoke-MiniStep data).data.count
if($null -eq $initial){throw 'Missing count'}
$null=Invoke-MiniStep snapshot
$watch=[Diagnostics.Stopwatch]::StartNew()
function Measure-MiniSample([int]$steps){
 $status=Invoke-MiniStep status
 $proc=Get-Process -Id $status.pid
 [pscustomobject]@{steps=$steps;elapsedMs=$watch.ElapsedMilliseconds;pid=$status.pid;connections=$status.connections;privateKiB=[math]::Round($proc.PrivateMemorySize64/1KB);handles=$proc.HandleCount;ideProcesses=@(Get-Process 微信开发者工具).Count;ideMiB=[math]::Round((Get-Process 微信开发者工具|Measure-Object PrivateMemorySize64 -Sum).Sum/1MB)}
}
$samples=@(Measure-MiniSample 0)
$lat=@()
for($i=1;$i -le $Rounds;$i++){
 $expected=$initial+$i
 $t=[Diagnostics.Stopwatch]::StartNew()
 $null=Invoke-MiniStep click '#add'
 $null=Invoke-MiniStep assert data count "$expected"
 $diff=Invoke-MiniStep snapshot --diff
 $page=Invoke-MiniStep page
 $state=Invoke-MiniStep data
 $lat+=$t.Elapsed.TotalMilliseconds
 if($state.data.count -ne $expected -or $page.title -ne 'MiniPilot smoke test' -or !$diff.page){throw "Unexpected state at round $i"}
 if($i%20 -eq 0 -or $i -eq $Rounds){$samples+=Measure-MiniSample ($i*5)}
}
$sorted=@($lat|Sort-Object)
[pscustomobject]@{rounds=$Rounds;commands=$Rounds*5;startCount=$initial;endCount=$expected;medianRoundMs=$sorted[[math]::Ceiling($Rounds*0.5)-1];p95RoundMs=$sorted[[math]::Ceiling($Rounds*0.95)-1];samples=$samples}|ConvertTo-Json -Depth 5
