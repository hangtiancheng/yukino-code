package project

const (
	DirName                = ".yukino"
	ConfigFilename         = "config.yaml"
	PromptsDir             = "prompts"
	SkillsDir              = ".agents/skills"
	WorkflowsDir           = "workflows"
	MaxResourceBytes       = 2 * 1024 * 1024
	MaxResourceFiles       = 2048
	MaxUntrackedSkillDepth = 1
	SkillGitQueryTimeoutMS = 10_000
)

var esmExtensions = map[string]bool{".js": true, ".mjs": true}

var safeChildEnvKeys = []string{
	"PATH", "HOME", "TMPDIR", "TEMP", "TMP", "LANG", "LC_ALL", "SYSTEMROOT", "WINDIR",
}

const (
	NotTrustedError          = "Project resources are not trusted or have been disposed."
	ChangedError             = "Project execution declarations changed; resolve project trust again."
	UnsafePathError          = "Project resources must be regular files/directories within the canonical project, without symlinks."
	UnsafeTrustPathError     = "Project trust storage must not contain symlinks or non-private state."
	CredentialReferenceError = "Project environment references may use only explicit project values or safe subprocess variables; global credentials are not available."

	InvalidProjectYAML   = "Invalid project YAML"
	InvalidProjectConfig = "Invalid project configuration"

	ProviderMissingError       = "Selected provider does not exist."
	ProviderRequiredError      = "A model/endpoint override requires a configured provider."
	DuplicateResourceError     = "Duplicate named project resource."
	InvalidMcpError            = "Invalid project MCP server."
	InvalidMcpURLError         = "Invalid project MCP URL."
	UnsafeMcpURLError          = "Project MCP URL must be HTTP(S) without embedded credentials."
	DuplicateProviderError     = "Duplicate project provider selection."
	IncompleteProviderError    = "Project provider selection requires a known provider or a complete target."
	BoundedFileError           = "Project resource is not a bounded regular file."
	TooManyFilesError          = "Too many project resources."
	InvalidCwdError            = "Project cwd must be a directory."
	DuplicateExtensionError    = "Duplicate project extension name."
	ExtensionPathRequiredError = "Enabled project extensions require a path."
	EsmRequiredError           = "Project extensions require an existing .js or .mjs ESM file."
	ExtensionNameConflictError = "Extension MCP name conflicts with an existing resource."
	ExtensionDisabledError     = "Extensions may not register disabled resources."
	ExtensionOwnershipError    = "Extensions can only unregister their own MCP resources."
	ActivateRequiredError      = "Project ESM extensions must export activate(context)."
	DisposeRequiredError       = "Extension activate must return a disposer or { dispose }."
	CleanupFailedError         = "Project resource cleanup failed."
)
