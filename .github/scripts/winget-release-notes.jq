"<!-- rstream-winget -->" as $marker |
(.body // "") as $notes |
if $notes | split("\n") | map(rtrimstr("\r")) | index($marker) then
  $notes
else
  $notes + (if $notes == "" then "" else "\n\n" end) +
  $marker + "\n### WinGet Community Repository\n\n" +
  "- [ ] Submit `rstream.rstream` " + .tag_name + " to Microsoft and link the pull request here.\n" +
  "- [ ] Verify this exact version in the default `winget` source.\n\n" +
  "[WinGet submission procedure](" + $guide + ")\n"
end
