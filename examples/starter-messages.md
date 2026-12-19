# Start a student Discord community

Use [the student community layout](student-community.yaml) in a test guild first. It has no guild IDs, bindings or credentials. Apply [the role-only bootstrap](staff-bootstrap.yaml) to the same private state, assign Organizers to Whacky, then review the full layout using the [provisioning guide](../docs/provisioning.md). In an existing guild, adopt matching resources by verified ID. Confirm that welcome, rules and announcements are read-only for ordinary members and that both staff text and voice are private.

Post and pin the examples below manually. Customize them with approved public links and a private reporting route that is monitored by moderators.

## Welcome

Welcome to our student computing community. Read **#rules**, then ask a question or introduce yourself in **#general**. You can share what you want to learn and which projects interest you. Academic year and other personal information are optional. Find sessions in **#workshops**, learning resources in **#engineering-pathways**, and collaborators in **#project-collaboration**.

## Rules

1. Treat people with respect. Harassment and discrimination are grounds for moderator action.
2. Keep credentials, private messages and other people’s personal data out of chat. Ask permission before sharing a person’s work, name or photo.
3. Keep security exercises and computing experiments on systems where you have permission.
4. Give constructive feedback and credit collaborators and sources.
5. Use the server’s approved private reporting route for safety and conduct concerns. Avoid posting incident details in public channels.

## Announcements

- **Activity** [title]
- **When** [date, time and timezone]
- **Where** [approved venue or link]
- **What to bring** [prerequisites]
- **Registration** [event ID and instructions]
- **Accessibility or questions** [approved contact route]

## Project recruitment

Post the outcome you are working toward, the skills learners can bring or practice, expected time commitment, and how to reach the team. Say whether you want a teammate, a mentor or a review. For showcases, include a working demo or repository and a short note on what you learned. Mentors should agree on a small goal and a check-in time, get consent before sharing work, and let students own their decisions and contributions.

## Role selection and onboarding

- **Slate** is for academic years. **Blue** is for engineering interests. **Green** is for workshops, competitions, recruitment, mentorship interest, recreation and compute interest. Offer these as optional self-selectable tags. Each starts with zero guild permission bits.
- **Red** is for organizers and moderators, **purple** for maintainers and contributors, and **ochre** for mentors and verified compute contributors. Assign these manually after agreeing on responsibility or verifying the contribution. Keep app roles, staff access and privileged roles out of self-selection.
- Review and add optional interest questions through Discord’s native onboarding UI. The YAML can manage default channels, while questions, answers and role selections are configured manually. After setting up Community, confirm the example defaults have at least five visible posting channels. Review the experience as an ordinary member before sharing an approved invitation.
- The layout intentionally grants no broad moderation permissions. Assign narrowly scoped access for moderators and Manage Events to trusted event organizers manually. Check role hierarchy in Discord.
