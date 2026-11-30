.pragma library

// Grades are [{ mark, weight }]; a mark of 0 doesn't count, like in KRÉTA.
function totals(grades) {
    let sum = 0, weights = 0
    for (let i = 0; i < grades.length; i++) {
        if (grades[i].mark > 0) {
            sum += grades[i].mark * grades[i].weight
            weights += grades[i].weight
        }
    }
    return { sum: sum, weights: weights }
}

function average(grades) {
    const t = totals(grades)
    return t.weights > 0 ? t.sum / t.weights : 0
}

// The next x,50 above the average and how many fives of the given weight
// reach it; null when there is no average yet or it is already 4,50.
function fivesNeeded(grades, weight) {
    const t = totals(grades)
    if (t.weights === 0)
        return null
    const now = t.sum / t.weights
    if (now >= 4.5)
        return null
    const target = now - Math.floor(now) < 0.5 ? Math.floor(now) + 0.5 : Math.floor(now) + 1.5
    // (sum + 5wn) / (weights + wn) >= target, with room for rounding error.
    const count = Math.max(1, Math.ceil((target * t.weights - t.sum) / (weight * (5 - target)) - 1e-9))
    return { target: target, count: count }
}

// 3.456 -> "3,46"
function format(value) {
    return value > 0 ? value.toFixed(2).replace(".", ",") : "–"
}
