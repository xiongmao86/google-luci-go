import call from "./api";

let GroupChooser = ($element, allowCreateGroup) => {
    this.$element = $element

    this.groupList = []


}

window.addEventListener('load', (event) => {
    console.log('page is fully loaded');

    let groupChooser = GroupChooser(document.getElementById("group-chooser"), true)

    const myPromise = new Promise((resolve, reject) => {

        setTimeout(() => {
            resolve(call("https://chrome-infra-auth-dev.appspot.com/auth/api/v1/groups?exclude_external=false"))
        }, 300)
    })

    myPromise.then(console.log("foo resolved"))
});

