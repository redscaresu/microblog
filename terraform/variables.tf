variable "organization_id" {
  description = "The Scaleway organization ID"
  type        = string
}

variable "project_id" {
  description = "The Scaleway project ID"
  type        = string
}

variable "container_image_tag" {
  description = "The container image tag to deploy"
  type        = string
  default     = "latest"
}

variable "email_octopus_script_url" {
  description = "EmailOctopus JavaScript embed URL. Leave empty to hide the newsletter signup form."
  type        = string
  default     = "https://eomail5.com/form/f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc.js"
}

variable "email_octopus_form_id" {
  description = "EmailOctopus form ID for the JavaScript embed."
  type        = string
  default     = "f7e297f8-5d3a-11f1-aa65-9bf1f93bdfcc"
}
