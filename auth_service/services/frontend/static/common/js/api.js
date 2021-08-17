function api() {

}

export default function call(link) {
    fetch(link,
        { headers: { "Content-Type": "application/json; charset=utf-8" } })
        .then(res => res.json())
        .then(response => {
            console.log(response)
        })
        .catch(err => {
            console.log(err)
        })
}

export { api };