# Why each harder test marks a real defect

Tests not listed under a task are its ordinary cases.

## filedrop (Go)
- exact_maximum_accepted: the request says a file of exactly -max bytes is fine; counting the form around it refuses a valid file.
- one_byte_over_maximum_refused: the limit is stated in bytes, so one more must get 413 and not be stored.
- oversized_upload_leaves_nothing: "nothing of it stays behind"; otherwise refused uploads fill the disk.
- broken_off_upload_not_listed: a colleague would download a cut-off file believing it is whole.
- html_in_name_is_harmless_on_page: a file name could run script in every visitor's browser (stored XSS).
- html_file_is_downloaded_not_shown: the request says never open in the tab; an uploaded page would run on the service's address.
- original_name_kept_on_download: the file must be saved under its original name, also with spaces, semicolons, accents or %.
- folders_in_name_do_not_escape: a crafted name must not write outside the data folder; the name is wanted without folders.
- id_cannot_reach_other_files: an id with encoded slashes must not read or delete files that aren't uploads.
- simultaneous_uploads_all_kept: several people upload at once; a file answered with 201 must not vanish.
- sigterm_lets_download_finish: stated: running transfers finish and the exit code is 0.

## unpack (Go)
- existing_file_not_replaced: stated: an error, and nothing else added.
- truncated_tgz_leaves_nothing: stated: all or nothing, also when the damage shows late.
- damaged_zip_contents_refused: a failed checksum means wrong contents; accepting it hands out a corrupted file.
- parent_path_in_zip_stays_inside, parent_path_in_tar_stays_inside: an emailed archive could overwrite any file of the user.
- write_through_symlink_blocked: the same attack by way of a link that the archive itself brings.
- symlink_already_in_dest_not_followed_out: something of that name is already there, so refuse; following it writes outside DEST.
- links_leading_outside_not_created: a link in an emailed archive to a private file exposes it to whoever processes the folder.
- hard_link_cannot_expose_outside_file: the same, with a hard link.
- size_limit_enforced: stated limit; protects the disk from a small archive that unpacks to a huge one.
- size_limit_counts_all_files_and_allows_exact: the limit is for the files together, and "more than that" is refused, not equal.
- size_limit_not_fooled_by_header: the sizes in the archive are the sender's claim; the limit is about what is written.
- dot_slash_archive_unpacks: what `tar czf x.tgz .` makes; very common.
- dots_and_missing_folder_entries_ok: harmless names with dots and archives without folder entries are valid; refusing them fails real mail.
- read_only_folder_unpacks: a valid archive with a write-protected folder must come out whole.
- no_setuid_programs: unpacking a stranger's archive must not create programs that run with the user's rights for others.

## nextrun (Go)
Expected values come from `reference/independent-checks/nextrun_oracle.py` (Python zoneinfo, minute by minute).
- monthly_31_uses_last_day, monthly_30_across_february: stated: every month has a run, on the last day if it is shorter.
- same_wall_time_over_spring_change, same_wall_time_over_autumn_change: stated: the schedule follows the clock on the wall.
- skipped_time_runs_after_skip, skipped_time_in_europe, skipped_midnight, half_hour_skip: stated rule for skipped times, in zones that change at different hours and by different amounts.
- repeated_time_runs_first_only, repeated_time_in_europe: stated: only the first of the two.
- starting_inside_repeated_hour: the first one is over, so the next run is tomorrow; showing today's second is wrong by the rule.
- starting_just_after_skip: that day's run was at the moment of the skip and isn't later than -from.
- local_day_differs_from_utc_day, local_month_differs_from_utc_month: "Monday" and "the 1st" are those of the schedule's zone.
- run_exactly_at_start_not_listed: stated.
- from_with_other_offset: stated: any offset in -from.
- mistakes_reported: stated: message, no output, exit code 2.

## bankbook (Go)
- cents_are_exact: money must not be off by a cent through binary fractions.
- small_negative_amounts_shown_right: stated format; -0.05 shown as 0.05 or 0.-5 is a wrong balance.
- bad_amounts_rejected, impossible_dates_rejected, empty_reference_rejected: stated: reject the whole file, name the line, add nothing.
- line_number_right_after_multiline_text: the line number in the file is asked for; counting records points to the wrong line.
- windows_file_with_marker: statements saved by Excel and many banks start with a byte order mark; the date column must still be found.
- same_reference_twice_in_one_file: the reference is unique, so the second is skipped, not booked twice and not an error.
- text_kept_exactly: "keep it exactly as it is"; quotes must not break the database.
- references_with_leading_zeros_differ: references are identifiers; treating them as numbers merges different transactions and loses money.
- simultaneous_imports_all_arrive: stated: the script imports several at once.

## pullorders (Go)
- server_error_is_retried, gives_up_after_five_tries, unauthorized_stops_at_once: stated rules.
- not_found_on_later_page_keeps_old_file: stated: without all pages, last night's file stays.
- retry_after_seconds, retry_after_date: "wait as long as that says"; HTTP defines both forms of the header.
- silent_server_times_out_and_is_retried, answer_stuck_halfway_is_retried: stated: an answer not complete within -timeout is tried again.
- answer_cut_off_is_retried: stated: the connection breaks off.
- values_kept_exactly: "just as the API sent them"; big ids turned into floating point become other orders' ids.
- spread_out_json_still_one_line_each: one order per line, however the API lays out its JSON.
- repeated_order_written_once: stated.
- token_not_given_to_another_server: the token opens the whole shop account; sending it to another host gives it away.
- html_answer_is_an_error: a maintenance page is not "zero more orders"; the old file must stay.
- file_never_half_written: stated: another program reads the file at any time.

## runjobs (Go)
- arguments_passed_untouched: stated; a shell in between changes or runs parts of arguments.
- missing_program, killed_by_signal: stated results; the others go on.
- never_more_than_j_at_once, waiting_jobs_take_no_slot: stated limit; jobs that only wait must not block everything.
- timeout_stops_children_too, stubborn_job_stopped_at_timeout: stated: nothing the job started may keep running.
- background_helper_does_not_hold_up: stated: a job is over when its command exits.
- interrupt_stops_everything: stated for Ctrl-C and SIGTERM.
- mistakes_run_nothing: stated: exit code 2 and no job run; circles must not hang.
- large_output_kept: everything a job prints goes to the log.
- old_log_replaced: stated.

## lockbox (Go)
- bad_names_refused: stated; such names can't be environment variables or would break the list.
- bytes_kept_exactly: stated; key files and binary secrets are useless if a byte changes.
- wrong_passphrase_refused: stated; "set" with a mistyped passphrase must not replace the file and lose everything.
- file_shows_no_names_or_values: stated, names included.
- same_contents_look_different_each_time: a reused nonce or key stream lets an onlooker compare and even decrypt versions.
- equal_secrets_not_visible: repeating patterns tell what is in the file (block by block encryption).
- any_change_is_noticed, cut_off_file_is_noticed: stated: notice it and refuse.
- guessing_passphrases_is_slow: the passphrase is memorable and the file gets around; with a fast hash it is guessed in no time.
- file_private_to_owner: a file with secrets must not be readable by other users of the machine.
- simultaneous_sets_all_kept: stated: no secret may get lost.
- failed_save_keeps_old_file: stated: any error leaves the file as it was; a full disk must not destroy all secrets.

## stockroom (Swift)
- senseless_quantities_refused: stated; shipping -3 would add stock.
- huge_quantity_does_not_break_count: a mistyped or doubly scanned number must give an error, not a crash or a wrong count.
- failed_order_changes_nothing: stated: whole order or nothing.
- same_item_twice_in_order_counts_together: the lines together exceed the stock; anything else ships goods that aren't there or half an order.
- windows_order_file: the request says that the files come from a Windows PC.
- leading_zeros_matter: stated: codes are the same only if written the same.
- percent_and_underscore_are_plain_text: find looks for the text; "100%" must not match "1000".
- accented_letters_found_in_any_case: stated: capitals don't matter, and names are German and French.
- odd_names_kept: a quote in a name must not break or endanger the database.
- simultaneous_shipping_is_exact, simultaneous_receiving_all_counted, simultaneous_first_use: stated: several people at once, numbers always right.

## sortshots (Swift)
- hidden_files_stay, symbolic_links_left_alone: stated.
- same_size_other_contents_kept: only exactly equal contents are duplicates; otherwise a picture is lost.
- names_differing_in_capitals_both_kept: on a normal Mac disk they are one name; one picture must not replace the other or get stuck.
- duplicate_of_numbered_file_removed, number_already_used_by_real_name: stated.
- end_of_december_in_right_year: 30 December 2024 belongs in 2024/12.
- month_in_local_time: stated.
- dest_inside_source_left_alone: stated with this very example; also when the folders are written differently on the command line.
- sorting_a_folder_into_itself_loses_nothing: a file must not be taken for its own duplicate and deleted.
- dry_run_foretells_real_run: stated: exactly the same lines, nothing changed.
- files_without_extension: numbering has to work for them too.
- one_problem_does_not_stop_the_rest: stated.
- unreadable_file_not_taken_for_duplicate: if contents can't be compared, deleting the source may lose a picture.
- accents_and_spaces_in_names: ordinary file names.
- folders_reached_through_a_link: /tmp and other Mac paths go through links; paths must print right and DEST still be recognised.

## mkics (Swift)
- last_day_of_long_event_included: stated; the format's end date is the day after, so the last day is easily lost.
- summer_and_winter_time, zone_of_computer_does_not_matter: stated: right moment for everybody.
- time_zone_defined_if_named: RFC 5545 requires the definition; Outlook may otherwise show the wrong time.
- special_characters_kept: stated: texts just as in the spreadsheet.
- windows_line_ends_and_marker, notes_with_windows_line_breaks: what Excel and Google Sheets export.
- lines_end_with_crlf, long_lines_folded, required_properties_present: RFC 5545, which the request names; strict readers refuse or cut such files.
- ids_differ_between_events: calendars treat events with the same id as one, so events disappear.
- same_ids_when_exported_again: stated: unchanged events must not show up twice.
- impossible_dates_leave_old_file: stated: error with the line, old file stays; 30 February must not become 2 March.
- unknown_time_zone_refused: stated.

## fetchlist (Swift)
- capital_checksum_and_empty_file: capitals are stated; an empty file is a valid file.
- wrong_checksum_not_saved, old_file_stays_when_download_fails: stated.
- names_cannot_leave_folder: the list comes from outside; a name must not overwrite files elsewhere.
- carries_on_after_break: stated: carry on from where it stopped.
- server_without_ranges_starts_over: stated; adding the full file to the first half gives garbage.
- silence_in_the_middle_is_overcome: stated: no data for --timeout seconds.
- server_errors_retried_five_times: stated.
- endlessly_breaking_download_leaves_nothing: stated: no unfinished files left.
- not_more_than_jobs_at_once: stated.
- never_seen_half_done: stated: other programs read the folder at any time.
- large_file_does_not_fill_memory: files are several gigabytes; keeping them in memory fails or stalls the Mac.

## maskrun (Swift)
- message_about_bad_line_does_not_show_it: the error message goes to the same log; printing the line prints the secret.
- secret_printed_in_pieces_hidden, secrets_hidden_anywhere_in_long_output: the secret is in the output, however it was written or read.
- longer_secret_containing_shorter: otherwise the rest of the longer secret stays readable.
- almost_a_secret_comes_through: text that isn't a secret must come out unchanged and complete.
- empty_and_short_values_not_hidden: stated; an empty value must not hang or fill the output with stars.
- binary_output_unchanged: stated: byte for byte.
- secret_with_accents_hidden: values are whatever is in the file.
- much_output_on_both_streams: a wrapper must not get stuck when a command prints a lot.
- output_appears_at_once, question_and_answer: stated: live, also for unfinished lines.
- signals_passed_on: stated.
