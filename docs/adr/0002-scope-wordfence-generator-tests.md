# Focus Wordfence generator scripts on feed selection and snapshot publication

The Wordfence generator scripts verify which feed the generator uses and whether it publishes a complete snapshot on success or preserves the previous snapshot on failure. They check whether the command succeeds or fails and compare the full file list and contents in both cases.

To keep these scenarios focused on the published advisories, we leave API authentication, command-line flag handling, exact exit codes and diagnostic messages outside the scope of this script suite.
