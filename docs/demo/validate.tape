Output docs/demo/validate.gif
Set Width 1440
Set Height 1000
Source docs/demo/common.tape

Hide
Type "export PATH=/tmp/report-demo/bin:/usr/bin:/bin; PS1='$ '; cd /tmp/report-demo/validate/acme-external; clear"
Enter
Show

Type "report validate"
Sleep 300ms
Enter
Sleep 3s
Type "report finding set F-002 targets S-14"
Sleep 300ms
Enter
Sleep 2s
Type "report validate && echo clean"
Sleep 300ms
Enter
Sleep 2s
Type "report finding get F-002"
Sleep 300ms
Enter
Sleep 4s
Hide
