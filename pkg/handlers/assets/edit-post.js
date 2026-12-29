var simplemde = new SimpleMDE({
    element: document.getElementById("content"),
    autoDownloadFontAwesome: false,
});

document.getElementById("edit-post-form").addEventListener("submit", function () {
    // Synchronize the content of the SimpleMDE editor with the underlying textarea
    document.getElementById("content").value = simplemde.value();

    // Ensure the textarea is focusable
    document.getElementById("content").style.display = "block";
});
