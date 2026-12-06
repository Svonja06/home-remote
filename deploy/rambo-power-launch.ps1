# Non-admin launcher: one UAC prompt, waits for the elevated install to finish.
$Inst = 'C:\Users\youruser\home-remote-setup\rambo-power\rambo-power-install.ps1'
$p = Start-Process -FilePath powershell.exe -Verb RunAs -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File',$Inst) -PassThru -Wait
Write-Output ("elevated exit=" + $p.ExitCode)
