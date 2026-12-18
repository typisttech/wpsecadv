## Content Exclusion

**Do not** read, list, or use the following directories unless necessary. These directories contain large amount of machine-generated data files; accessing them waste tokens and is irrelevant to most tasks:

- ./data
- ./dist

## Go filesystem access

Prefer `os.Root` for filesystem operations within a directory. Pass the open
`*os.Root` to helpers and use its methods with relative paths. Use `os.Rename`
for moves between roots on the same filesystem.
