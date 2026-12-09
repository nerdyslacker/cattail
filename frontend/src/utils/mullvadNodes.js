const compare = (left, right) => left.localeCompare(right, undefined, { sensitivity: 'base' })

export const groupMullvadNodes = (nodes, query = '') => {
    const needle = query.trim().toLocaleLowerCase()
    const source = nodes ?? []
    const filtered = needle
        ? source.filter(node => [node.country, node.city, node.name].some(value => value.toLocaleLowerCase().includes(needle)))
        : source
    const countries = new Map()

    for (const node of [...filtered].sort((left, right) =>
        compare(left.country, right.country) ||
        compare(left.city, right.city) ||
        compare(left.name, right.name) ||
        compare(left.id, right.id)
    )) {
        let country = countries.get(node.country_code)
        if (!country) {
            country = { country: node.country, countryCode: node.country_code, cities: [], cityMap: new Map() }
            countries.set(node.country_code, country)
        }
        let city = country.cityMap.get(node.city_code)
        if (!city) {
            city = { city: node.city, cityCode: node.city_code, nodes: [] }
            country.cityMap.set(node.city_code, city)
            country.cities.push(city)
        }
        city.nodes.push(node)
    }

    return [...countries.values()].map(({ cityMap, ...country }) => country)
}
