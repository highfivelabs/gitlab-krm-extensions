# Changelog

What changes for someone who installs gitlab-krm-extensions. Each release
moves its entries out of "Unreleased".

## Unreleased

- A create that GitLab's GraphQL API refuses is sent again once the cause is
  put right, instead of waiting for a person, for `ComplianceRequirement`,
  `GroupEpicBoard`, `GroupSavedReply`, `ProjectJobTokenGroupPolicies`,
  `ProjectJobTokenProjectPolicies`, `ProjectSavedReply`,
  `ProjectTargetBranchRule`, `ProjectWorkItemSavedView`,
  `SecurityAttributeCategory` and `UserSavedReply`. "Refused" means the
  mutation answered errors and no object, or the token lacks the permission.
- A refused create of `ComplianceFramework`, `ComplianceFrameworkFromTemplate`,
  `GroupValueStreamAnalytics` or `ProjectValueStreamAnalytics` still says
  `CreateOutcomeUnknown`: these writes make more than the one object. Look in
  GitLab, then set `krm.hfl.dev/adopt-id` to what was made, or remove
  `krm.hfl.dev/creating` once nothing was.
